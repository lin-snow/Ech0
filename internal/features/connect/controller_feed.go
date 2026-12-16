package connect

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/cache"
	"github.com/lin-snow/ech0/internal/egress"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

const (
	feedDefaultPageSize = 20
	feedMaxPageSize     = 50
	feedPeerConcurrency = 8
	feedPeerTimeout     = 3 * time.Second
	feedPageBudget      = 10 * time.Second
	feedSessionTTL      = 5 * time.Minute
	feedSessionEntries  = 256
)

// Feed fans out to peers and merges their public timelines. It holds only
// short-lived session buffers; no peer Echo is ever written to the database.
type Feed struct {
	peers    PeerStore
	egress   Egress
	client   *http.Client
	sessions *cache.Cache[*feedSession]
}

func NewFeed(peers PeerStore, gateway Egress) *Feed {
	if peers == nil || gateway == nil {
		panic("connect: incomplete feed dependencies")
	}
	return &Feed{
		peers:  peers,
		egress: gateway,
		client: gateway.Client(egress.ProfileConnect),
		sessions: cache.New[*feedSession](cache.Options{
			MaxEntries: feedSessionEntries,
			TTL:        feedSessionTTL,
			Jitter:     -1,
		}),
	}
}

func (h *Handler) ListConnectFeed(ctx context.Context, req *apipb.ListConnectFeedRequest) (*apipb.ListConnectFeedResponse, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeConnectUser); err != nil {
		return nil, err
	}
	if err := authz.Authorize(authz.ActorFrom(ctx), authz.ConnectFeed, authz.Resource{}); err != nil {
		return nil, err
	}
	return h.feed.Page(ctx, req.GetPageSize(), req.GetPageToken())
}

func (f *Feed) Page(ctx context.Context, size int32, pageToken string) (*apipb.ListConnectFeedResponse, error) {
	pageSize, err := normalizeFeedPageSize(size)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, feedPageBudget)
	defer cancel()
	if pageToken == "" {
		return f.firstPage(ctx, pageSize)
	}
	return f.nextPage(ctx, pageToken, pageSize)
}

func (f *Feed) firstPage(ctx context.Context, pageSize int) (*apipb.ListConnectFeedResponse, error) {
	peers, err := f.peers.ListEnabled(ctx)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	if len(peers) == 0 {
		return &apipb.ListConnectFeedResponse{}, nil
	}
	session := newFeedSession(peers)
	f.loadPages(ctx, session, pageSize, true)
	items := f.takePage(ctx, session, pageSize)

	token := ""
	if !session.done() {
		token, err = newFeedToken()
		if err != nil {
			return nil, apierror.Internal(err)
		}
		f.sessions.Set(f.sessions.Key("feed", token), session)
	}
	return feedResponse(session, items, token), nil
}

func (f *Feed) nextPage(ctx context.Context, token string, pageSize int) (*apipb.ListConnectFeedResponse, error) {
	key := f.sessions.Key("feed", token)
	session, ok := f.sessions.Get(key)
	if !ok {
		return nil, cursorExpired()
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	items := f.takePage(ctx, session, pageSize)
	next := ""
	if !session.done() {
		next = token
		f.sessions.Set(key, session)
	}
	return feedResponse(session, items, next), nil
}

func (f *Feed) takePage(ctx context.Context, session *feedSession, pageSize int) []mergedItem {
	items := make([]mergedItem, 0, pageSize)
	for len(items) < pageSize {
		if f.needsRefill(session, pageSize) {
			f.loadPages(ctx, session, pageSize, false)
			if headIndex(session) < 0 {
				break
			}
		}
		index := headIndex(session)
		if index < 0 {
			break
		}
		state := session.peers[index]
		items = append(items, mergedItem{peer: state.peer, echo: state.buffer[0]})
		state.buffer = state.buffer[1:]
	}
	return items
}

func (f *Feed) needsRefill(session *feedSession, pageSize int) bool {
	threshold := max(1, pageSize/2)
	for _, state := range session.peers {
		if state.failed || state.exhausted || state.token == "" {
			continue
		}
		if len(state.buffer) < threshold {
			return true
		}
	}
	return false
}

type pageResult struct {
	echoes []*apipb.Echo
	next   string
	err    error
}

// loadPages fetches one page per eligible peer in parallel. It is called with
// the session either unshared (first page) or locked (later pages).
func (f *Feed) loadPages(ctx context.Context, session *feedSession, pageSize int, first bool) {
	indexes := make([]int, 0, len(session.peers))
	for index, state := range session.peers {
		if state.failed || state.exhausted {
			continue
		}
		if first && state.token != "" {
			continue
		}
		if !first && state.token == "" {
			continue
		}
		indexes = append(indexes, index)
	}
	if len(indexes) == 0 {
		return
	}
	results := make([]pageResult, len(indexes))
	sem := make(chan struct{}, feedPeerConcurrency)
	var wg sync.WaitGroup
	for position, index := range indexes {
		wg.Add(1)
		go func(position, index int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			state := session.peers[index]
			fetchCtx, cancel := context.WithTimeout(ctx, feedPeerTimeout)
			defer cancel()
			if err := f.egress.ValidateURL(fetchCtx, state.peer.URL); err != nil {
				results[position].err = err
				return
			}
			echoes, next, err := f.fetchPage(fetchCtx, state.peer.URL, state.token, pageSize)
			results[position] = pageResult{echoes: echoes, next: next, err: err}
		}(position, index)
	}
	wg.Wait()
	for position, index := range indexes {
		session.apply(index, results[position])
	}
}

func (s *feedSession) apply(index int, result pageResult) {
	state := s.peers[index]
	if result.err != nil {
		state.failed = true
		s.addError(state.peer, result.err.Error())
		return
	}
	for _, echo := range result.echoes {
		if echo.GetVisibility() != string(entity.VisibilityPublic) {
			state.failed = true
			s.addError(state.peer, "peer returned a non-public Echo")
			return
		}
	}
	for _, echo := range result.echoes {
		id, ok := entity.ParseEchoID(echo.GetId())
		if !ok || echo.GetCreateTime() == nil {
			continue
		}
		key := state.peer.InstanceID + "\x00" + id.String()
		if _, seen := s.seen[key]; seen {
			continue
		}
		s.seen[key] = struct{}{}
		state.buffer = append(state.buffer, echo)
	}
	state.token = result.next
	state.exhausted = result.next == ""
}

func (f *Feed) fetchPage(ctx context.Context, base, token string, pageSize int) ([]*apipb.Echo, string, error) {
	endpoint, err := url.Parse(strings.TrimRight(base, "/") + feedPath)
	if err != nil {
		return nil, "", errors.New("invalid peer url")
	}
	query := endpoint.Query()
	query.Set("visibility", string(entity.VisibilityPublic))
	query.Set("page_size", strconv.Itoa(pageSize))
	if token != "" {
		query.Set("page_token", token)
	}
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, "", errors.New("build feed request")
	}
	req.Header.Set("Accept", peerRequestAccept)
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, "", errors.New("feed request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("peer returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, feedBodyLimit+1))
	if err != nil {
		return nil, "", errors.New("read feed response")
	}
	if int64(len(body)) > feedBodyLimit {
		return nil, "", fmt.Errorf("feed page exceeds %d bytes", feedBodyLimit)
	}
	var page apipb.ListEchoesResponse
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(body, &page); err != nil {
		return nil, "", errors.New("decode feed response")
	}
	return page.GetEchoes(), page.GetNextPageToken(), nil
}

type mergedItem struct {
	peer entity.ConnectPeer
	echo *apipb.Echo
}

func headIndex(session *feedSession) int {
	best := -1
	for index, state := range session.peers {
		if len(state.buffer) == 0 {
			continue
		}
		if best < 0 || echoBefore(state.buffer[0], session.peers[best].buffer[0]) {
			best = index
		}
	}
	return best
}

// echoBefore reports whether a sorts before b under (create_time DESC, id
// DESC). A UUIDv7 id is comparable, so the peer's total order is the
// aggregate's total order.
func echoBefore(a, b *apipb.Echo) bool {
	at, bt := a.GetCreateTime().AsTime(), b.GetCreateTime().AsTime()
	if !at.Equal(bt) {
		return at.After(bt)
	}
	return a.GetId() > b.GetId()
}

func feedResponse(session *feedSession, items []mergedItem, next string) *apipb.ListConnectFeedResponse {
	out := &apipb.ListConnectFeedResponse{
		Items:         make([]*apipb.ConnectFeedItem, 0, len(items)),
		NextPageToken: next,
	}
	for _, item := range items {
		echo := remoteEcho(item.echo)
		out.Items = append(out.Items, &apipb.ConnectFeedItem{
			Origin: &apipb.ConnectPeerRef{
				Id:         item.peer.ID.Format(),
				InstanceId: item.peer.InstanceID,
				Name:       item.peer.Name,
				Url:        item.peer.URL,
				LogoUrl:    item.peer.LogoURL,
			},
			Echo:      echo,
			RemoteUrl: strings.TrimRight(item.peer.URL, "/") + "/echo/" + echo.GetId(),
		})
	}
	if len(session.errors) > 0 {
		out.Partial = true
		out.Errors = session.errorSlice()
	}
	return out
}

// remoteEcho clears the peer-local author id. Attachment URLs stay relative to
// the File id: the client joins them with the item's origin, so the feed never
// bakes a peer origin into the Echo payload.
func remoteEcho(echo *apipb.Echo) *apipb.Echo {
	out := proto.Clone(echo).(*apipb.Echo)
	out.AuthorId = ""
	return out
}

func normalizeFeedPageSize(size int32) (int, error) {
	if size < 0 {
		return 0, apierror.InvalidField("page_size", "must not be negative")
	}
	if size == 0 {
		return feedDefaultPageSize, nil
	}
	return min(int(size), feedMaxPageSize), nil
}

func newFeedToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("connect: generate feed token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
