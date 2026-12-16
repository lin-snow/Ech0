package comment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/pagination"
	"github.com/lin-snow/ech0/internal/pagination/cursor"
	"github.com/lin-snow/ech0/internal/setting"
	"github.com/lin-snow/ech0/pkg/common/collection"
)

const (
	maxCommentRunes       = 1000
	maxCommentName        = 100
	maxCommentEmail       = 254
	maxCommentWebsite     = 512
	maxCommentUserAgent   = 512
	maxCommentSearchBytes = 128
	maxCommentBatch       = 100

	minCommentSubmit = 2 * time.Second
	maxCommentForm   = 24 * time.Hour

	commentBurstWindow     = time.Minute
	commentSustainedWindow = time.Hour
	commentDup             = 90 * time.Second
)

// CommentCaptcha is the narrow proof-of-work surface the comment service uses.
type CommentCaptcha interface {
	Config() setting.Captcha
	Verify(token string) error
}

// CommentSettings is the read-only settings surface the comment service uses.
type CommentSettings interface {
	Snapshot() *setting.Snapshot
}

// CommentService owns guest and member comments. It stores an author snapshot
// at write time; the user row is referenced but never needed to render.
type CommentService struct {
	comments CommentStore
	echoes   EchoReader
	users    UserReader
	settings CommentSettings
	captcha  CommentCaptcha
	bus      *eventbus.Bus
	signKey  []byte
	now      func() time.Time
}

func NewCommentService(
	comments CommentStore,
	echoes EchoReader,
	users UserReader,
	settings CommentSettings,
	captcha CommentCaptcha,
	bus *eventbus.Bus,
	signKey []byte,
) *CommentService {
	switch {
	case comments == nil:
		panic("service: comment repository is required")
	case echoes == nil:
		panic("service: echo repository is required")
	case users == nil:
		panic("service: user repository is required")
	case settings == nil:
		panic("service: setting service is required")
	case len(signKey) == 0:
		panic("service: comment signing key is required")
	}
	return &CommentService{
		comments: comments,
		echoes:   echoes,
		users:    users,
		settings: settings,
		captcha:  captcha,
		bus:      bus,
		signKey:  signKey,
		now:      time.Now,
	}
}

type CommentForm struct {
	EchoID          string
	Enabled         bool
	RequireApproval bool
	CaptchaEnabled  bool
	FormToken       string
	MinSubmitMS     int64
	MaxAgeSeconds   int64
}

type CommentCreateInput struct {
	EchoID        string
	ParentID      string
	AuthorName    string
	AuthorEmail   string
	AuthorWebsite string
	Content       string
	FormToken     string
	Honeypot      string
	CaptchaToken  string
	ClientIP      string
	UserAgent     string
}

type CommentListInput struct {
	PageSize  int32
	PageToken string
	Status    string
	EchoID    string
	Search    string
	Pinned    *bool
}

type CommentPage struct {
	Items         []entity.Comment
	NextPageToken string
}

func (s *CommentService) Form(ctx context.Context, actor authz.Actor, rawEchoID, clientIP string) (CommentForm, error) {
	e, err := s.readableEcho(ctx, actor, rawEchoID)
	if err != nil {
		return CommentForm{}, err
	}
	cfg := s.commentConfig()
	form := CommentForm{
		EchoID:          e.ID.Format(),
		Enabled:         cfg.Enabled,
		RequireApproval: cfg.RequireApproval,
		CaptchaEnabled:  s.captchaEnabled(),
	}
	if !cfg.Enabled {
		return form, nil
	}
	form.FormToken = s.formToken(e.ID, s.hashIP(clientIP))
	form.MinSubmitMS = minCommentSubmit.Milliseconds()
	form.MaxAgeSeconds = int64(maxCommentForm / time.Second)
	return form, nil
}

func (s *CommentService) Create(ctx context.Context, actor authz.Actor, in CommentCreateInput) (entity.Comment, error) {
	if err := authz.Admit(actor, authz.CommentCreate); err != nil {
		return entity.Comment{}, err
	}
	cfg := s.commentConfig()
	if !cfg.Enabled {
		return entity.Comment{}, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "comments are closed")
	}
	if strings.TrimSpace(in.Honeypot) != "" {
		return entity.Comment{}, apierror.InvalidField("honeypot", "must be empty")
	}

	e, err := s.readableEcho(ctx, actor, in.EchoID)
	if err != nil {
		return entity.Comment{}, err
	}
	if e.IsDraft() {
		return entity.Comment{}, apierror.Aborted(apierror.ReasonEchoNotPublished, "a draft accepts no comments")
	}
	ipHash := s.hashIP(in.ClientIP)
	if err := s.verifyFormToken(in.FormToken, e.ID, ipHash); err != nil {
		return entity.Comment{}, err
	}
	if s.captchaEnabled() {
		if s.captcha == nil {
			return entity.Comment{}, apierror.Internal(errors.New("comment: captcha is not configured"))
		}
		if err := s.captcha.Verify(strings.TrimSpace(in.CaptchaToken)); err != nil {
			return entity.Comment{}, err
		}
	}

	content, err := commentContent(in.Content)
	if err != nil {
		return entity.Comment{}, err
	}
	now := s.now()
	c := entity.NewComment(entity.NewCommentID(), e.ID, now)
	c.Content = content
	c.IPHash = ipHash
	c.UserAgent = truncateRunes(strings.TrimSpace(in.UserAgent), maxCommentUserAgent)

	var author *entity.UserID
	if actor.Authenticated() {
		if !actor.HasScope(authz.ScopeCommentWrite) {
			return entity.Comment{}, &authz.DenialError{
				Action: authz.CommentCreate.Name(),
				Reason: authz.ReasonScopeMissing,
			}
		}
		user, err := s.users.Get(ctx, actor.UserID())
		if err != nil {
			return entity.Comment{}, apierror.Unauthenticated("account no longer exists")
		}
		id := user.ID
		author = &id
		c.Source = entity.CommentSourceMember
		c.Status = entity.CommentStatusApproved
		c.AuthorID = author
		name := user.Nickname
		if name == "" {
			name = user.Username
		}
		c.AuthorName = truncateRunes(name, maxCommentName)
	} else {
		name, err := commentName(in.AuthorName)
		if err != nil {
			return entity.Comment{}, err
		}
		email, err := commentEmail(in.AuthorEmail)
		if err != nil {
			return entity.Comment{}, err
		}
		website, err := commentWebsite(in.AuthorWebsite)
		if err != nil {
			return entity.Comment{}, err
		}
		c.Source = entity.CommentSourceGuest
		c.AuthorName = name
		c.AuthorEmail = email
		c.AuthorWebsite = website
		if cfg.RequireApproval {
			c.Status = entity.CommentStatusPending
		} else {
			c.Status = entity.CommentStatusApproved
		}
	}

	if err := s.checkRate(ctx, now, ipHash, c.AuthorEmail, author); err != nil {
		return entity.Comment{}, err
	}
	parent, err := s.parent(ctx, e.ID, in.ParentID)
	if err != nil {
		return entity.Comment{}, err
	}
	c.ParentID = parent

	duplicate, err := s.comments.ExistsDuplicate(ctx, CommentDuplicate{
		EchoID:   e.ID,
		Content:  c.Content,
		IPHash:   ipHash,
		Email:    c.AuthorEmail,
		AuthorID: author,
		Since:    now.Add(-commentDup),
	})
	if err != nil {
		return entity.Comment{}, apierror.Internal(err)
	}
	if duplicate {
		return entity.Comment{}, apierror.Aborted(apierror.ReasonConflict, "a duplicate comment was just posted")
	}

	if err := s.comments.Create(ctx, c); err != nil {
		if errors.Is(err, entity.ErrConflict) {
			return entity.Comment{}, apierror.InvalidField("parent_id", "parent comment is not available")
		}
		return entity.Comment{}, apierror.Internal(err)
	}
	if c.Public() {
		s.bus.Notify(ctx, event.CommentCreated{Comment: c})
	}
	return c, nil
}

func (s *CommentService) ListEcho(ctx context.Context, actor authz.Actor, rawEchoID string) ([]entity.Comment, error) {
	e, err := s.readableEcho(ctx, actor, rawEchoID)
	if err != nil {
		return nil, err
	}
	comments, err := s.comments.Thread(ctx, e.ID)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	return publicThread(comments), nil
}

// Get reads one publicly visible comment. A comment still pending moderation,
// rejected, or deleted reads as not found.
func (s *CommentService) Get(ctx context.Context, actor authz.Actor, rawID string) (entity.Comment, error) {
	c, err := s.comment(ctx, rawID)
	if err != nil {
		return entity.Comment{}, err
	}
	if !c.Public() {
		return entity.Comment{}, apierror.NotFound("comment", rawID)
	}
	if _, err := s.readableEcho(ctx, actor, c.EchoID.Format()); err != nil {
		return entity.Comment{}, err
	}
	return c, nil
}

// BatchModerate applies one action to a set of comments and returns each row
// after the write; a deleted row comes back as its tombstone.
func (s *CommentService) BatchModerate(ctx context.Context, actor authz.Actor, action string, rawIDs []string) ([]entity.Comment, error) {
	if err := s.Batch(ctx, actor, action, rawIDs); err != nil {
		return nil, err
	}
	out := make([]entity.Comment, 0, len(rawIDs))
	for _, raw := range rawIDs {
		id, ok := entity.ParseCommentID(strings.TrimSpace(raw))
		if !ok {
			continue
		}
		c, err := s.comments.Get(ctx, id)
		if err != nil {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *CommentService) List(ctx context.Context, actor authz.Actor, pageSize int32, pageToken string) (CommentPage, error) {
	limit, err := pagination.Limit(pageSize)
	if err != nil {
		return CommentPage{}, apierror.InvalidField("page_size", "must not be negative")
	}
	order := pagination.NormalizedSort{By: "created_at", Order: pagination.OrderDesc}
	hash := pagination.Hash(pagination.KindComment, order.TokenOrder(), "public", actor.CursorKey())
	token, err := cursor.Decode(pageToken, pagination.KindComment, order.TokenOrder(), hash)
	if err != nil {
		return CommentPage{}, apierror.InvalidField("page_token", "page_token does not match the request")
	}
	status := entity.CommentStatusApproved
	page, err := s.comments.ListPage(ctx, CommentFilter{
		ViewerID: viewerOf(actor),
		Status:   &status,
		Desc:     true,
		After:    token.After(),
		Limit:    limit,
	})
	if err != nil {
		return CommentPage{}, apierror.Internal(err)
	}
	return commentPage(page, pagination.KindComment, order, hash)
}

func (s *CommentService) ListAdmin(ctx context.Context, actor authz.Actor, in CommentListInput) (CommentPage, error) {
	if err := authz.Admit(actor, authz.CommentModerate); err != nil {
		return CommentPage{}, err
	}
	limit, err := pagination.Limit(in.PageSize)
	if err != nil {
		return CommentPage{}, apierror.InvalidField("page_size", "must not be negative")
	}
	search := strings.TrimSpace(in.Search)
	if len(search) > maxCommentSearchBytes {
		return CommentPage{}, apierror.InvalidField("search", "must be at most 128 bytes")
	}
	var status *entity.CommentStatus
	if raw := strings.ToLower(strings.TrimSpace(in.Status)); raw != "" {
		value := entity.CommentStatus(raw)
		if !value.Valid() {
			return CommentPage{}, apierror.InvalidField("status", "must be pending, approved, or rejected")
		}
		status = &value
	}
	var echoID *entity.EchoID
	if raw := strings.TrimSpace(in.EchoID); raw != "" {
		id, ok := entity.ParseEchoID(raw)
		if !ok {
			return CommentPage{}, apierror.InvalidField("echo_id", "invalid echo id")
		}
		echoID = &id
	}
	order := pagination.NormalizedSort{By: "created_at", Order: pagination.OrderDesc}
	hash := pagination.Hash(
		pagination.KindComment,
		order.TokenOrder(),
		actor.CursorKey(),
		statusKey(status),
		echoKey(echoID),
		search,
		hotKey(in.Pinned),
	)
	token, err := cursor.Decode(in.PageToken, pagination.KindComment, order.TokenOrder(), hash)
	if err != nil {
		return CommentPage{}, apierror.InvalidField("page_token", "page_token does not match the request")
	}
	page, err := s.comments.ListPage(ctx, CommentFilter{
		ViewerID: viewerOf(actor),
		EchoID:   echoID,
		Status:   status,
		Search:   search,
		Pinned:   in.Pinned,
		Desc:     true,
		After:    token.After(),
		Limit:    limit,
	})
	if err != nil {
		return CommentPage{}, apierror.Internal(err)
	}
	return commentPage(page, pagination.KindComment, order, hash)
}

func (s *CommentService) UpdateStatus(ctx context.Context, actor authz.Actor, rawID, rawStatus string, expected *uint64) (entity.Comment, error) {
	c, err := s.moderated(ctx, actor, rawID)
	if err != nil {
		return entity.Comment{}, err
	}
	status := entity.CommentStatus(strings.ToLower(strings.TrimSpace(rawStatus)))
	if !status.Valid() {
		return entity.Comment{}, apierror.InvalidField("status", "must be pending, approved, or rejected")
	}
	now := s.now()
	c, err = s.comments.SetStatus(ctx, c.ID, status, expected, now)
	if err != nil {
		return entity.Comment{}, commentError(err, c.ID)
	}
	s.bus.Notify(ctx, event.CommentStatusUpdated{Comment: c})
	return c, nil
}

func (s *CommentService) UpdatePinned(ctx context.Context, actor authz.Actor, rawID string, pinned bool, expected *uint64) (entity.Comment, error) {
	c, err := s.moderated(ctx, actor, rawID)
	if err != nil {
		return entity.Comment{}, err
	}
	if !c.Public() {
		return entity.Comment{}, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "only approved comments can be pinned")
	}
	now := s.now()
	c, err = s.comments.SetPinned(ctx, c.ID, pinned, expected, now)
	if err != nil {
		return entity.Comment{}, commentError(err, c.ID)
	}
	return c, nil
}

func (s *CommentService) Delete(ctx context.Context, actor authz.Actor, rawID string) error {
	if err := authz.Admit(actor, authz.CommentDelete); err != nil {
		return err
	}
	c, err := s.comment(ctx, rawID)
	if err != nil {
		return err
	}
	if err := authz.Authorize(actor, authz.CommentDelete, authz.CommentResource(c)); err != nil {
		return err
	}
	if _, err := s.readableEcho(ctx, actor, c.EchoID.Format()); err != nil {
		return err
	}
	now := s.now()
	if err := s.comments.SoftDelete(ctx, c.ID, now); err != nil {
		return commentError(err, c.ID)
	}
	c.DeletedAt = &now
	c.UpdatedAt = now
	c.Version++
	s.bus.Notify(ctx, event.CommentDeleted{Comment: c})
	return nil
}

func (s *CommentService) Batch(ctx context.Context, actor authz.Actor, action string, rawIDs []string) error {
	if err := authz.Admit(actor, authz.CommentModerate); err != nil {
		return err
	}
	ids, err := parseCommentIDs(rawIDs)
	if err != nil {
		return err
	}
	if len(ids) == 0 || len(ids) > maxCommentBatch {
		return apierror.InvalidField("ids", "must contain between 1 and 100 comments")
	}
	comments, err := s.comments.GetByIDs(ctx, ids, viewerOf(actor))
	if err != nil {
		return apierror.Internal(err)
	}
	if len(comments) != len(ids) {
		return apierror.InvalidField("ids", "one or more comments were not found")
	}

	now := s.now()
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "approve", "reject":
		status := entity.CommentStatusApproved
		if strings.EqualFold(action, "reject") {
			status = entity.CommentStatusRejected
		}
		if err := s.comments.BatchStatus(ctx, ids, status, now); err != nil {
			return commentError(err, ids[0])
		}
		for i := range comments {
			comments[i].Status = status
			comments[i].UpdatedAt = now
			comments[i].Version++
			s.bus.Notify(ctx, event.CommentStatusUpdated{Comment: comments[i]})
		}
	case "delete":
		if err := s.comments.BatchDelete(ctx, ids, now); err != nil {
			return commentError(err, ids[0])
		}
		for i := range comments {
			comments[i].DeletedAt = &now
			comments[i].UpdatedAt = now
			comments[i].Version++
			s.bus.Notify(ctx, event.CommentDeleted{Comment: comments[i]})
		}
	default:
		return apierror.InvalidField("action", "must be approve, reject, or delete")
	}
	return nil
}

func (s *CommentService) moderated(ctx context.Context, actor authz.Actor, rawID string) (entity.Comment, error) {
	c, err := s.comment(ctx, rawID)
	if err != nil {
		return entity.Comment{}, err
	}
	if err := authz.Authorize(actor, authz.CommentModerate, authz.CommentResource(c)); err != nil {
		return entity.Comment{}, err
	}
	if _, err := s.readableEcho(ctx, actor, c.EchoID.Format()); err != nil {
		return entity.Comment{}, err
	}
	return c, nil
}

func (s *CommentService) comment(ctx context.Context, rawID string) (entity.Comment, error) {
	id, ok := entity.ParseCommentID(strings.TrimSpace(rawID))
	if !ok {
		return entity.Comment{}, apierror.InvalidField("id", "invalid comment id")
	}
	c, err := s.comments.Get(ctx, id)
	if err != nil {
		return entity.Comment{}, commentError(err, id)
	}
	if c.Deleted() {
		return entity.Comment{}, apierror.NotFound("comment", id.Format())
	}
	return c, nil
}

func (s *CommentService) readableEcho(ctx context.Context, actor authz.Actor, rawID string) (entity.Echo, error) {
	id, ok := entity.ParseEchoID(strings.TrimSpace(rawID))
	if !ok {
		return entity.Echo{}, apierror.InvalidField("echo_id", "invalid echo id")
	}
	e, err := s.echoes.Get(ctx, id)
	if err != nil {
		return entity.Echo{}, echoError(err, id)
	}
	if err := authz.Authorize(actor, authz.EchoRead, authz.EchoResource(e)); err != nil {
		return entity.Echo{}, err
	}
	return e, nil
}

func (s *CommentService) parent(ctx context.Context, echoID entity.EchoID, rawID string) (*entity.CommentID, error) {
	rawID = strings.TrimSpace(rawID)
	if rawID == "" {
		return nil, nil
	}
	id, ok := entity.ParseCommentID(rawID)
	if !ok {
		return nil, apierror.InvalidField("parent_id", "invalid parent comment id")
	}
	parent, err := s.comments.Get(ctx, id)
	if err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return nil, apierror.InvalidField("parent_id", "parent comment was not found")
		}
		return nil, apierror.Internal(err)
	}
	if parent.EchoID != echoID {
		return nil, apierror.InvalidField("parent_id", "parent comment belongs to another echo")
	}
	if parent.Deleted() || !parent.Status.Public() {
		return nil, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "parent comment is not available")
	}
	return &id, nil
}

func (s *CommentService) checkRate(ctx context.Context, now time.Time, ipHash, email string, author *entity.UserID) error {
	minute, err := s.comments.CountRecent(ctx, CommentRate{
		IPHash: ipHash, Email: email, AuthorID: author, Since: now.Add(-commentBurstWindow),
	})
	if err != nil {
		return apierror.Internal(err)
	}
	hour, err := s.comments.CountRecent(ctx, CommentRate{
		IPHash: ipHash, Email: email, AuthorID: author, Since: now.Add(-commentSustainedWindow),
	})
	if err != nil {
		return apierror.Internal(err)
	}
	if (ipHash != "" && minute.IP >= 3) || (ipHash != "" && hour.IP >= 20) ||
		(email != "" && minute.Email >= 3) || (author != nil && minute.Author >= 3) {
		return apierror.RateLimited(commentBurstWindow, map[string]string{"scope": "comment"})
	}
	return nil
}

func (s *CommentService) commentConfig() setting.Comment {
	if cfg, ok := setting.Value[setting.Comment](s.settings.Snapshot(), setting.KeyComment); ok {
		return cfg
	}
	return setting.DefaultComment()
}

func (s *CommentService) captchaEnabled() bool {
	if s.captcha == nil {
		return false
	}
	cfg := s.captcha.Config()
	return cfg.Enabled && cfg.ProtectComment
}

func (s *CommentService) formToken(echoID entity.EchoID, ipHash string) string {
	payload := echoID.String() + "|" + strconv.FormatInt(s.now().Unix(), 10) + "|" + ipHash
	signature := s.sign("form:" + payload)
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." +
		base64.RawURLEncoding.EncodeToString(signature)
}

func (s *CommentService) verifyFormToken(token string, echoID entity.EchoID, ipHash string) error {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return invalidFormToken()
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return invalidFormToken()
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return invalidFormToken()
	}
	if !hmac.Equal(signature, s.sign("form:"+string(payload))) {
		return invalidFormToken()
	}
	fields := strings.SplitN(string(payload), "|", 3)
	if len(fields) != 3 || fields[0] != echoID.String() || !hmac.Equal([]byte(fields[2]), []byte(ipHash)) {
		return invalidFormToken()
	}
	issued, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return invalidFormToken()
	}
	age := s.now().Sub(time.Unix(issued, 0))
	if age < minCommentSubmit || age > maxCommentForm {
		return invalidFormToken()
	}
	return nil
}

func (s *CommentService) sign(value string) []byte {
	mac := hmac.New(sha256.New, s.signKey)
	mac.Write([]byte(value))
	return mac.Sum(nil)
}

func (s *CommentService) hashIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	mac := hmac.New(sha256.New, s.signKey)
	mac.Write([]byte("ip:" + ip))
	return hex.EncodeToString(mac.Sum(nil))
}

func publicThread(comments []entity.Comment) []entity.Comment {
	index := make(map[entity.CommentID]entity.Comment, len(comments))
	keep := make(map[entity.CommentID]struct{}, len(comments))
	for _, c := range comments {
		index[c.ID] = c
		if c.Public() {
			keep[c.ID] = struct{}{}
		}
	}
	for id := range keep {
		parent := index[id].ParentID
		for parent != nil {
			keep[*parent] = struct{}{}
			parent = index[*parent].ParentID
		}
	}
	out := make([]entity.Comment, 0, len(keep))
	for _, c := range comments {
		if _, ok := keep[c.ID]; !ok {
			continue
		}
		if c.Public() {
			out = append(out, c)
		} else {
			out = append(out, tombstone(c))
		}
	}
	return out
}

// tombstone keeps the tree edge without exposing content that never passed
// moderation or has been deleted.
func tombstone(c entity.Comment) entity.Comment {
	deletedAt := c.DeletedAt
	if deletedAt == nil {
		at := c.UpdatedAt
		deletedAt = &at
	}
	return entity.Comment{
		Mutable: entity.Mutable[entity.CommentID]{
			Base: entity.Base[entity.CommentID]{
				ID:        c.ID,
				CreatedAt: c.CreatedAt,
			},
			UpdatedAt: c.UpdatedAt,
			Version:   c.Version,
		},
		EchoID:    c.EchoID,
		ParentID:  c.ParentID,
		DeletedAt: deletedAt,
	}
}

func commentPage(page pagination.Page[entity.Comment], kind string, order pagination.NormalizedSort, hash uint64) (CommentPage, error) {
	next := ""
	if page.Next != nil {
		var err error
		next, err = cursor.Encode(pagination.Token{
			Version:    pagination.Version,
			Kind:       kind,
			Order:      order.TokenOrder(),
			Key:        *page.Next,
			FilterHash: hash,
		})
		if err != nil {
			return CommentPage{}, apierror.Internal(err)
		}
	}
	return CommentPage{Items: page.Items, NextPageToken: next}, nil
}

func commentContent(raw string) (string, error) {
	content := strings.TrimSpace(raw)
	if content == "" {
		return "", apierror.InvalidField("content", "is required")
	}
	if utf8.RuneCountInString(content) > maxCommentRunes {
		return "", apierror.InvalidField("content", "must be at most 1000 characters")
	}
	for _, r := range content {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if unicode.IsControl(r) {
			return "", apierror.InvalidField("content", "contains control characters")
		}
	}
	return content, nil
}

func commentName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", apierror.InvalidField("author_name", "is required")
	}
	if utf8.RuneCountInString(name) > maxCommentName {
		return "", apierror.InvalidField("author_name", "must be at most 100 characters")
	}
	return name, nil
}

func commentEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" {
		return "", apierror.InvalidField("author_email", "is required")
	}
	if len(email) > maxCommentEmail {
		return "", apierror.InvalidField("author_email", "must be at most 254 bytes")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address == "" {
		return "", apierror.InvalidField("author_email", "is invalid")
	}
	return strings.ToLower(addr.Address), nil
}

func commentWebsite(raw string) (string, error) {
	website := strings.TrimSpace(raw)
	if website == "" {
		return "", nil
	}
	if utf8.RuneCountInString(website) > maxCommentWebsite {
		return "", apierror.InvalidField("author_website", "must be at most 512 characters")
	}
	u, err := url.Parse(website)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", apierror.InvalidField("author_website", "must be an http or https URL")
	}
	return website, nil
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit])
}

func parseCommentIDs(raw []string) ([]entity.CommentID, error) {
	ids := make([]entity.CommentID, 0, len(raw))
	for _, item := range raw {
		id, ok := entity.ParseCommentID(strings.TrimSpace(item))
		if !ok {
			return nil, apierror.InvalidField("ids", "contains an invalid comment id")
		}
		ids = append(ids, id)
	}
	return collection.Unique(ids), nil
}

func statusKey(status *entity.CommentStatus) string {
	if status == nil {
		return ""
	}
	return string(*status)
}

func echoKey(id *entity.EchoID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func viewerOf(actor authz.Actor) *entity.UserID {
	if !actor.Authenticated() {
		return nil
	}
	id := actor.UserID()
	return &id
}

func hotKey(pinned *bool) string {
	if pinned == nil {
		return ""
	}
	return collection.BoolKey(*pinned)
}

func invalidFormToken() error {
	return apierror.InvalidField("form_token", "is invalid or expired; reload the form")
}

func commentError(err error, id entity.CommentID) error {
	switch {
	case errors.Is(err, entity.ErrNotFound):
		return apierror.NotFound("comment", id.Format())
	case errors.Is(err, entity.ErrConflict), errors.Is(err, entity.ErrDuplicate):
		return apierror.Aborted(apierror.ReasonConflict, "comment was modified; reload and retry")
	default:
		return apierror.Internal(err)
	}
}

// echoError maps the repository's Echo sentinels for a comment read: the
// comment feature only ever reads the Echo it is attaching to.
func echoError(err error, id entity.EchoID) error {
	if errors.Is(err, entity.ErrNotFound) {
		return apierror.NotFound("echo", id.Format())
	}
	if errors.Is(err, entity.ErrConflict) {
		return apierror.Aborted(apierror.ReasonConflict, "echo was modified; reload and retry")
	}
	if errors.Is(err, entity.ErrFileOwnerConflict) {
		return apierror.AlreadyExists("file_attachment", id.Format())
	}
	return apierror.Internal(err)
}
