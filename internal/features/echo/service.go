package echo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/pagination"
	"github.com/lin-snow/ech0/internal/pagination/cursor"
	"github.com/lin-snow/ech0/internal/visitor"
	"github.com/lin-snow/ech0/pkg/common/collection"
)

const (
	maxEchoSearchBytes = 128
	maxEchoTags        = 20
	maxEchoTagName     = 40
)

// EchoService owns the timeline: Echo rows, their explicit attachment/tag
// links, the rich-card extension, and the reaction aggregates. Files, users,
// and tags stay their own aggregates; this service only references them.
type EchoService struct {
	echoes    EchoStore
	tags      TagStore
	reactions ReactionStore
	likes     LikeStore
	comments  CommentStore
	files     FileIndex
	users     UserIndex
	bus       *eventbus.Bus
	now       func() time.Time
}

func NewEchoService(
	echoes EchoStore,
	tags TagStore,
	reactions ReactionStore,
	likes LikeStore,
	comments CommentStore,
	files FileIndex,
	users UserIndex,
	bus *eventbus.Bus,
) *EchoService {
	switch {
	case echoes == nil:
		panic("service: echo repository is required")
	case tags == nil:
		panic("service: tag repository is required")
	case reactions == nil:
		panic("service: reaction repository is required")
	case likes == nil:
		panic("service: like repository is required")
	case comments == nil:
		panic("service: comment repository is required")
	case files == nil:
		panic("service: file repository is required")
	case users == nil:
		panic("service: user repository is required")
	}
	return &EchoService{
		echoes:    echoes,
		tags:      tags,
		reactions: reactions,
		likes:     likes,
		comments:  comments,
		files:     files,
		users:     users,
		bus:       bus,
		now:       time.Now,
	}
}

type EchoAttachmentInput struct {
	FileID   string
	Position int32
	IsCover  bool
}

type EchoExtensionInput struct {
	Type          string
	SchemaVersion int32
	Payload       map[string]any
}

type EchoInput struct {
	Kind        string
	Title       string
	Content     string
	Layout      string
	Visibility  string
	Attachments []EchoAttachmentInput
	TagIDs      []string
	Extension   *EchoExtensionInput
	CreatedAt   *time.Time
	// Mask selects the fields an update replaces; empty means the whole
	// resource. Names are protobuf field paths.
	Mask []string
}

type EchoListInput struct {
	PageSize       int32
	PageToken      string
	Search         string
	TagIDs         []string
	SortBy         string
	SortOrder      string
	DateFrom       *time.Time
	DateTo         *time.Time
	Visibility     string
	Mine           bool
	AuthorUsername string
	Kind           string
	Status         string
}

type TagView struct {
	Tag        entity.Tag
	UsageCount int
}

type ReactionView struct {
	Type    entity.ReactionType
	Emoji   string
	Count   int
	Reacted bool
}

// LikeActorView is one member in a like list. Visitors are only ever a count.
type LikeActorView struct {
	User    entity.User
	LikedAt time.Time
}

// LikePage is one page of member likes plus the Visitor remainder.
type LikePage struct {
	Actors        []LikeActorView
	VisitorCount  int
	NextPageToken string
}

// EchoAttachmentView is one ordered attachment: the resolved File plus the
// position stored on the join row.
type EchoAttachmentView struct {
	File     entity.File
	Position int
	IsCover  bool
}

// EchoView is the read shape: the Echo plus resolved references. Nothing in
// here is stored on the Echo row.
type EchoView struct {
	Echo         entity.Echo
	Username     string
	Nickname     string
	AvatarFileID *entity.FileID
	Attachments  []EchoAttachmentView
	Tags         []TagView
	Reactions    []ReactionView
	Likes        LikeCount
	CommentCount int
}

type EchoPage struct {
	Items         []EchoView
	NextPageToken string
}

// FeedItem is the public syndication projection: no reactions, no tag usage
// counts, nothing a reader cannot see anonymously.
type FeedItem struct {
	Echo     entity.Echo
	Username string
	Nickname string
	Files    []entity.File
	Tags     []entity.Tag
}

func (s *EchoService) Create(ctx context.Context, actor authz.Actor, in EchoInput) (EchoView, error) {
	if err := authz.Admit(actor, authz.EchoCreate); err != nil {
		return EchoView{}, err
	}
	now := s.now().UTC()
	e, err := s.build(ctx, actor, in, nil, now)
	if err != nil {
		return EchoView{}, err
	}
	if err := validateContentRefs(e, nil); err != nil {
		return EchoView{}, err
	}
	if err := s.echoes.Create(ctx, e); err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	// A draft has not happened yet as far as readers are concerned; only a
	// short Echo is created in the published state.
	if e.Status == entity.EchoStatusPublished {
		s.bus.Notify(ctx, event.EchoCreated{Echo: e})
	}
	return s.view(ctx, actor, e)
}

func (s *EchoService) Get(ctx context.Context, actor authz.Actor, rawID string) (EchoView, error) {
	e, err := s.readable(ctx, actor, rawID)
	if err != nil {
		return EchoView{}, err
	}
	return s.view(ctx, actor, e)
}

func (s *EchoService) Update(ctx context.Context, actor authz.Actor, rawID string, in EchoInput, expected *uint64) (EchoView, error) {
	e, err := s.editable(ctx, actor, rawID)
	if err != nil {
		return EchoView{}, err
	}
	now := s.now().UTC()
	next, err := s.build(ctx, actor, in, &e, now)
	if err != nil {
		return EchoView{}, err
	}
	if err := validateContentRefs(next, e.Attachments); err != nil {
		return EchoView{}, err
	}
	want := e.Version
	if expected != nil {
		want = *expected
	}
	if want == 0 {
		return EchoView{}, apierror.InvalidField("expected_version", "must be at least 1")
	}
	if err := s.echoes.Update(ctx, next, want, now); err != nil {
		if errors.Is(err, entity.ErrConflict) {
			return EchoView{}, apierror.Aborted(apierror.ReasonConflict, "echo was modified; reload and retry")
		}
		return EchoView{}, echoError(err, next.ID)
	}
	next.Version = want + 1
	next.UpdatedAt = now
	// A draft edit is not a publication; only a published Echo has readers
	// whose mirrors or webhooks need to hear about the change.
	if e.Status == entity.EchoStatusPublished {
		s.bus.Notify(ctx, event.EchoUpdated{Echo: next})
	}
	return s.view(ctx, actor, next)
}

// PutAttachment adds or moves one attachment. The operation is idempotent:
// repeating the same position is a no-op except for the version bump.
func (s *EchoService) PutAttachment(ctx context.Context, actor authz.Actor, rawID, rawFileID string, position int32, expected *uint64) (EchoView, error) {
	e, err := s.editable(ctx, actor, rawID)
	if err != nil {
		return EchoView{}, err
	}
	fileID, apiErr := parseAttachmentFileID(rawFileID)
	if apiErr != nil {
		return EchoView{}, apiErr
	}
	if position < 0 {
		return EchoView{}, apierror.InvalidField("position", "must not be negative")
	}
	if err := s.validateAttachmentChange(ctx, actor, e, fileID); err != nil {
		return EchoView{}, err
	}
	want := e.Version
	if expected != nil {
		want = *expected
	}
	if want == 0 {
		return EchoView{}, apierror.InvalidField("expected_version", "must be at least 1")
	}
	now := s.now().UTC()
	if err := s.echoes.PutAttachment(ctx, e.ID, fileID, int(position), want, now); err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	next, err := s.echoes.Get(ctx, e.ID)
	if err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	if e.Status == entity.EchoStatusPublished {
		s.bus.Notify(ctx, event.EchoUpdated{Echo: next})
	}
	return s.view(ctx, actor, next)
}

// DeleteAttachment detaches one file. An absent link is a successful no-op.
func (s *EchoService) DeleteAttachment(ctx context.Context, actor authz.Actor, rawID, rawFileID string, expected *uint64) (EchoView, error) {
	e, err := s.editable(ctx, actor, rawID)
	if err != nil {
		return EchoView{}, err
	}
	fileID, apiErr := parseAttachmentFileID(rawFileID)
	if apiErr != nil {
		return EchoView{}, apiErr
	}
	if slices.Contains(entity.AttachmentRefs(e.Content), fileID) {
		return EchoView{}, apierror.Aborted("attachment_in_use", "file is referenced by the content")
	}
	want := e.Version
	if expected != nil {
		want = *expected
	}
	if want == 0 {
		return EchoView{}, apierror.InvalidField("expected_version", "must be at least 1")
	}
	now := s.now().UTC()
	if err := s.echoes.DeleteAttachment(ctx, e.ID, fileID, want, now); err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	next, err := s.echoes.Get(ctx, e.ID)
	if err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	if e.Status == entity.EchoStatusPublished {
		s.bus.Notify(ctx, event.EchoUpdated{Echo: next})
	}
	return s.view(ctx, actor, next)
}

func parseAttachmentFileID(raw string) (entity.FileID, *apierror.Error) {
	id, ok := entity.ParseFileID(strings.TrimSpace(raw))
	if !ok {
		return entity.FileID{}, apierror.InvalidField("file_id", "invalid file id")
	}
	return id, nil
}

// validateAttachmentChange reuses the full-save attachment rules so a single
// add cannot bypass the one-media-category or one-heavy-file constraints.
func (s *EchoService) validateAttachmentChange(ctx context.Context, actor authz.Actor, e entity.Echo, fileID entity.FileID) error {
	in := make([]EchoAttachmentInput, 0, len(e.Attachments)+1)
	for _, a := range e.Attachments {
		if a.FileID == fileID {
			continue
		}
		in = append(in, EchoAttachmentInput{FileID: a.FileID.String(), Position: int32(a.Position)})
	}
	in = append(in, EchoAttachmentInput{FileID: fileID.String(), Position: int32(len(in))})
	_, err := s.attachments(ctx, actor, in, e.AuthorID, e.Kind)
	return err
}

func (s *EchoService) Delete(ctx context.Context, actor authz.Actor, rawID string) error {
	e, err := s.deletable(ctx, actor, rawID)
	if err != nil {
		return err
	}
	if err := s.echoes.Delete(ctx, e.ID, s.now()); err != nil {
		return echoError(err, e.ID)
	}
	s.bus.Notify(ctx, event.EchoDeleted{Echo: e})
	return nil
}

// Publish makes an Article readable to its audience. Publishing an already
// published Article is idempotent and emits no second event.
func (s *EchoService) Publish(ctx context.Context, actor authz.Actor, rawID string) (EchoView, error) {
	e, err := s.editable(ctx, actor, rawID)
	if err != nil {
		return EchoView{}, err
	}
	if !e.IsArticle() {
		return EchoView{}, apierror.InvalidField("kind", "only an article can be published")
	}
	if e.Status == entity.EchoStatusPublished {
		return s.view(ctx, actor, e)
	}
	if !e.ArticleComplete() {
		return EchoView{}, apierror.InvalidField("content", "an article needs a title and content")
	}
	if err := validateContentRefs(e, nil); err != nil {
		return EchoView{}, err
	}
	now := s.now().UTC()
	changed, err := s.echoes.Publish(ctx, e.ID, now, now)
	if err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	next, err := s.echoes.Get(ctx, e.ID)
	if err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	if changed {
		s.bus.Notify(ctx, event.EchoPublished{Echo: next})
	}
	return s.view(ctx, actor, next)
}

// Unpublish returns a published Article to draft. It is idempotent and emits
// no event: going back to draft is not a publication.
func (s *EchoService) Unpublish(ctx context.Context, actor authz.Actor, rawID string) (EchoView, error) {
	e, err := s.editable(ctx, actor, rawID)
	if err != nil {
		return EchoView{}, err
	}
	if !e.IsArticle() {
		return EchoView{}, apierror.InvalidField("kind", "only an article can be unpublished")
	}
	if e.Status == entity.EchoStatusDraft {
		return s.view(ctx, actor, e)
	}
	now := s.now().UTC()
	if _, err := s.echoes.Unpublish(ctx, e.ID, now); err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	next, err := s.echoes.Get(ctx, e.ID)
	if err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	return s.view(ctx, actor, next)
}

// SetCover chooses an attached image as the Article cover. An empty file id
// clears it. A short Echo has no cover.
func (s *EchoService) SetCover(ctx context.Context, actor authz.Actor, rawID, rawFileID string) (EchoView, error) {
	e, err := s.editable(ctx, actor, rawID)
	if err != nil {
		return EchoView{}, err
	}
	if !e.IsArticle() {
		return EchoView{}, apierror.InvalidField("kind", "only an article has a cover")
	}
	current, hasCover := e.Cover()
	var cover *entity.FileID
	if raw := strings.TrimSpace(rawFileID); raw == "" {
		if !hasCover {
			return s.view(ctx, actor, e)
		}
		e.ClearCover()
	} else {
		id, ok := entity.ParseFileID(raw)
		if !ok {
			return EchoView{}, apierror.InvalidField("file_id", "invalid file id")
		}
		if hasCover && current.FileID == id {
			return s.view(ctx, actor, e)
		}
		if err := e.SetCover(id); err != nil {
			return EchoView{}, apierror.InvalidField("file_id", "cover must be an attached file")
		}
		files, err := s.files.GetByIDs(ctx, []entity.FileID{id})
		if err != nil {
			return EchoView{}, apierror.Internal(err)
		}
		if len(files) != 1 || fileKind(files[0].MIMEType) != "image" {
			return EchoView{}, apierror.InvalidField("file_id", "cover must be an image")
		}
		cover = &id
	}
	now := s.now().UTC()
	if err := s.echoes.SetCover(ctx, e.ID, cover, now); err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	next, err := s.echoes.Get(ctx, e.ID)
	if err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	if e.Status == entity.EchoStatusPublished {
		s.bus.Notify(ctx, event.EchoUpdated{Echo: next})
	}
	return s.view(ctx, actor, next)
}

// validateContentRefs rejects a rendered file reference that does not resolve
// to an attachment of the same Echo. Removing a reference that used to be
// attached is a conflict: the content still needs the file.
func validateContentRefs(e entity.Echo, previous []entity.Attachment) error {
	attached := make(map[entity.FileID]struct{}, len(e.Attachments))
	for _, a := range e.Attachments {
		attached[a.FileID] = struct{}{}
	}
	before := make(map[entity.FileID]struct{}, len(previous))
	for _, a := range previous {
		before[a.FileID] = struct{}{}
	}
	for _, id := range entity.AttachmentRefs(e.Content) {
		if _, ok := attached[id]; ok {
			continue
		}
		if _, ok := before[id]; ok {
			return apierror.Aborted("attachment_in_use", "file is referenced by the content")
		}
		return apierror.InvalidField("content", "referenced file is not attached")
	}
	return nil
}

func (s *EchoService) List(ctx context.Context, actor authz.Actor, in EchoListInput) (EchoPage, error) {
	if err := authz.Admit(actor, authz.EchoRead); err != nil {
		return EchoPage{}, err
	}
	limit, err := pagination.Limit(in.PageSize)
	if err != nil {
		return EchoPage{}, apierror.InvalidField("page_size", "must not be negative")
	}
	kind, err := parseEchoKind(in.Kind)
	if err != nil {
		return EchoPage{}, err
	}
	status := entity.EchoStatus(strings.TrimSpace(in.Status))
	if status != "" && !status.Valid() {
		return EchoPage{}, apierror.InvalidField("status", "must be draft or published")
	}
	drafts := status == entity.EchoStatusDraft
	if drafts {
		if !actor.Authenticated() {
			return EchoPage{}, &authz.DenialError{Action: authz.EchoRead.Name(), Reason: authz.ReasonUnauthenticated}
		}
		if !in.Mine {
			return EchoPage{}, apierror.PermissionDenied(apierror.ReasonNotOwner, "draft listings are author-only")
		}
		if kind == nil || *kind != entity.EchoKindArticle {
			return EchoPage{}, apierror.InvalidField("kind", "draft listings require kind=article")
		}
	}

	sortBy := strings.ToLower(strings.TrimSpace(in.SortBy))
	var order pagination.NormalizedSort
	if drafts {
		if sortBy != "" && sortBy != "updated_at" {
			return EchoPage{}, apierror.InvalidField("sort_by", "draft listings are ordered by updated_at")
		}
		switch strings.ToLower(strings.TrimSpace(in.SortOrder)) {
		case "", "desc":
		default:
			return EchoPage{}, apierror.InvalidField("sort_order", "draft listings are newest first")
		}
		order = pagination.NormalizedSort{By: "updated_at", Order: pagination.OrderDesc}
	} else {
		switch sortBy {
		case "", "created_at", "create_time", "published_at", "publish_time":
		default:
			return EchoPage{}, apierror.InvalidField("sort_by", "only publish_time is supported")
		}
		order = pagination.NormalizedSort{By: "published_at", Order: pagination.OrderDesc}
		switch strings.ToLower(strings.TrimSpace(in.SortOrder)) {
		case "", "desc":
		case "asc":
			order.Order = pagination.OrderAsc
		default:
			return EchoPage{}, apierror.InvalidField("sort_order", "must be asc or desc")
		}
	}

	search := strings.TrimSpace(in.Search)
	if len(search) > maxEchoSearchBytes {
		return EchoPage{}, apierror.InvalidField("search", "must be at most 128 bytes")
	}
	tagIDs, err := parseEchoTagIDs(in.TagIDs)
	if err != nil {
		return EchoPage{}, err
	}
	visibility, err := parseEchoVisibility(in.Visibility)
	if err != nil {
		return EchoPage{}, err
	}
	if drafts {
		visibility = nil
	} else if visibility == nil && !actor.Authenticated() {
		public := entity.VisibilityPublic
		visibility = &public
	}
	if in.DateFrom != nil && in.DateTo != nil && in.DateFrom.After(*in.DateTo) {
		return EchoPage{}, apierror.InvalidField("date_from", "must not be after date_to")
	}
	if in.Mine && !actor.Authenticated() {
		return EchoPage{}, &authz.DenialError{Action: authz.EchoRead.Name(), Reason: authz.ReasonUnauthenticated}
	}
	authorUsername := strings.ToLower(strings.TrimSpace(in.AuthorUsername))
	if in.Mine && authorUsername != "" {
		return EchoPage{}, apierror.InvalidField("author_username", "cannot be combined with mine")
	}

	hash := pagination.Hash(
		pagination.KindEcho,
		order.TokenOrder(),
		actor.CursorKey(),
		kindKey(kind),
		statusKey(status),
		search,
		joinTagIDs(tagIDs),
		visibilityKey(visibility),
		collection.BoolKey(in.Mine),
		authorUsername,
		timeKey(in.DateFrom),
		timeKey(in.DateTo),
	)
	token, err := cursor.Decode(in.PageToken, pagination.KindEcho, order.TokenOrder(), hash)
	if err != nil {
		return EchoPage{}, apierror.InvalidField("page_token", "page_token does not match the request")
	}

	var author *entity.UserID
	if in.Mine {
		id := actor.UserID()
		author = &id
	} else if authorUsername != "" {
		user, found, err := s.users.LookupByUsername(ctx, authorUsername)
		if err != nil {
			return EchoPage{}, apierror.Internal(err)
		}
		if !found {
			return EchoPage{Items: []EchoView{}}, nil
		}
		id := user.ID
		author = &id
	}

	storeStatus := entity.EchoStatusPublished
	if drafts {
		storeStatus = entity.EchoStatusDraft
	}
	page, err := s.echoes.ListPage(ctx, EchoFilter{
		ViewerID:   viewerOf(actor),
		AuthorID:   author,
		Kind:       kind,
		Status:     storeStatus,
		Visibility: visibility,
		Search:     search,
		TagIDs:     tagIDs,
		From:       in.DateFrom,
		To:         in.DateTo,
		Desc:       order.Order == pagination.OrderDesc,
		After:      token.After(),
		Limit:      limit,
	})
	if err != nil {
		return EchoPage{}, apierror.Internal(err)
	}

	next := ""
	if page.Next != nil {
		next, err = cursor.Encode(pagination.Token{
			Version:    pagination.Version,
			Kind:       pagination.KindEcho,
			Order:      order.TokenOrder(),
			Key:        *page.Next,
			FilterHash: hash,
		})
		if err != nil {
			return EchoPage{}, apierror.Internal(err)
		}
	}
	items, err := s.hydrate(ctx, actor, page.Items)
	if err != nil {
		return EchoPage{}, err
	}
	return EchoPage{Items: items, NextPageToken: next}, nil
}

// Feed returns the newest public Echoes for syndication. It is not a List
// variant: no actor can widen the visibility, and the projection drops
// reactions and tag usage so a feed request stays one small page read.
func (s *EchoService) Feed(ctx context.Context, limit int) ([]FeedItem, error) {
	if limit <= 0 {
		return []FeedItem{}, nil
	}
	public := entity.VisibilityPublic
	page, err := s.echoes.ListPage(ctx, EchoFilter{
		Visibility: &public,
		Desc:       true,
		Limit:      limit,
	})
	if err != nil {
		return nil, apierror.Internal(err)
	}
	refs, err := s.loadReferences(ctx, page.Items)
	if err != nil {
		return nil, err
	}
	items := make([]FeedItem, 0, len(page.Items))
	for _, e := range page.Items {
		user, ok := refs.users[e.AuthorID]
		if !ok {
			return nil, apierror.Internal(fmt.Errorf("service: echo %s has no author", e.ID.Format()))
		}
		attachments := append([]entity.Attachment(nil), e.Attachments...)
		sort.Slice(attachments, func(i, j int) bool { return attachments[i].Position < attachments[j].Position })
		files := make([]entity.File, 0, len(attachments))
		for _, a := range attachments {
			f, ok := refs.files[a.FileID]
			if !ok {
				return nil, apierror.Internal(fmt.Errorf("service: echo %s references missing file %s", e.ID.Format(), a.FileID.Format()))
			}
			files = append(files, f)
		}
		tags := make([]entity.Tag, 0, len(e.TagIDs))
		for _, id := range e.TagIDs {
			t, ok := refs.tags[id]
			if !ok {
				return nil, apierror.Internal(fmt.Errorf("service: echo %s references missing tag %s", e.ID.Format(), id.Format()))
			}
			tags = append(tags, t)
		}
		items = append(items, FeedItem{Echo: e, Username: user.Username, Nickname: user.Nickname, Files: files, Tags: tags})
	}
	return items, nil
}

// PublicEchoRef is an application read model for public indexes. It is not an
// entity and not a repository type: HTTP only sees this shape.
type PublicEchoRef struct {
	ID        entity.EchoID
	Kind      entity.EchoKind
	UpdatedAt time.Time
}

// PublicEchoRefs returns the public Echo references a crawler may index.
func (s *EchoService) PublicEchoRefs(ctx context.Context, limit, offset int) ([]PublicEchoRef, error) {
	refs, err := s.echoes.ListPublicRefs(ctx, limit, offset)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	out := make([]PublicEchoRef, len(refs))
	for i, ref := range refs {
		out[i] = PublicEchoRef(ref)
	}
	return out, nil
}

// PublicStats is the cache fingerprint input for public documents.
func (s *EchoService) PublicStats(ctx context.Context) (int, time.Time, error) {
	count, updated, err := s.echoes.GetPublicStats(ctx)
	if err != nil {
		return 0, time.Time{}, apierror.Internal(err)
	}
	return count, updated, nil
}

func (s *EchoService) Random(ctx context.Context, actor authz.Actor) (EchoView, error) {
	if err := authz.Admit(actor, authz.EchoRead); err != nil {
		return EchoView{}, err
	}
	e, err := s.echoes.GetRandom(ctx, EchoFilter{
		ViewerID: viewerOf(actor),
	})
	if err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return EchoView{}, apierror.NotFound("echo", "random")
		}
		return EchoView{}, apierror.Internal(err)
	}
	if err := authz.Authorize(actor, authz.EchoRead, authz.EchoResource(e)); err != nil {
		return EchoView{}, err
	}
	return s.view(ctx, actor, e)
}

func (s *EchoService) ListTags(ctx context.Context, actor authz.Actor) ([]TagView, error) {
	if err := authz.Admit(actor, authz.EchoRead); err != nil {
		return nil, err
	}
	rows, err := s.tags.List(ctx, viewerOf(actor))
	if err != nil {
		return nil, apierror.Internal(err)
	}
	out := make([]TagView, 0, len(rows))
	for _, row := range rows {
		out = append(out, TagView{Tag: row.Tag, UsageCount: row.Count})
	}
	return out, nil
}

func (s *EchoService) GetTag(ctx context.Context, actor authz.Actor, rawID string) (TagView, error) {
	id, ok := entity.ParseTagID(rawID)
	if !ok {
		return TagView{}, apierror.InvalidField("name", "must be a tag id")
	}
	tags, err := s.ListTags(ctx, actor)
	if err != nil {
		return TagView{}, err
	}
	for _, tag := range tags {
		if tag.Tag.ID == id {
			return tag, nil
		}
	}
	return TagView{}, apierror.NotFound("tag", rawID)
}

func (s *EchoService) CreateTag(ctx context.Context, actor authz.Actor, rawName string) (TagView, error) {
	if err := authz.Admit(actor, authz.TagCreate); err != nil {
		return TagView{}, err
	}
	name, err := cleanTagName(rawName)
	if err != nil {
		return TagView{}, err
	}
	if existing, err := s.tags.GetByName(ctx, name); err == nil {
		return s.tagView(ctx, actor, existing)
	} else if !errors.Is(err, entity.ErrNotFound) {
		return TagView{}, apierror.Internal(err)
	}

	slug := entity.TagSlug(name)
	for attempt := range 8 {
		candidate := slug
		if attempt > 0 {
			candidate = fmt.Sprintf("%s-%d", slug, attempt+1)
		}
		tag := entity.Tag{
			Mutable: entity.NewMutable(entity.TagID(uuid.NewV7()), s.now().UTC()),
			Name:    name,
			Slug:    candidate,
		}
		if err := s.tags.Create(ctx, tag); err == nil {
			return s.tagView(ctx, actor, tag)
		} else if !errors.Is(err, entity.ErrDuplicate) {
			return TagView{}, apierror.Internal(err)
		}
		// A concurrent create may have won with the same name; reuse it.
		if existing, err := s.tags.GetByName(ctx, name); err == nil {
			return s.tagView(ctx, actor, existing)
		}
	}
	return TagView{}, apierror.Internal(errors.New("service: tag slug space exhausted"))
}

func (s *EchoService) DeleteTag(ctx context.Context, actor authz.Actor, rawID string) error {
	if err := authz.Admit(actor, authz.TagDelete); err != nil {
		return err
	}
	id, ok := entity.ParseTagID(rawID)
	if !ok {
		return apierror.InvalidField("id", "invalid tag id")
	}
	if err := s.tags.Delete(ctx, id); err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return apierror.NotFound("tag", id.Format())
		}
		return apierror.Internal(err)
	}
	return nil
}

// requirePublished rejects engagement on a draft. A draft is author-only, so
// even its author cannot like, react, or comment on it.
func requirePublished(e entity.Echo) error {
	if e.IsDraft() {
		return apierror.Aborted(apierror.ReasonEchoNotPublished, "a draft accepts no engagement")
	}
	return nil
}

func (s *EchoService) ReactionCatalog() []entity.ReactionEmoji {
	return entity.ReactionCatalog()
}

func (s *EchoService) AddReaction(ctx context.Context, actor authz.Actor, rawID, rawType string) ([]ReactionView, error) {
	if err := authz.Admit(actor, authz.ReactionCreate); err != nil {
		return nil, err
	}
	viewer, err := s.interactionViewer(ctx, actor)
	if err != nil {
		return nil, err
	}
	e, typ, err := s.reactionTarget(ctx, actor, rawID, rawType)
	if err != nil {
		return nil, err
	}
	if err := requirePublished(e); err != nil {
		return nil, err
	}
	reaction := entity.Reaction{
		EchoID:     e.ID,
		Type:       typ,
		UserID:     viewer.UserID,
		VisitorKey: viewer.VisitorKey,
		CreatedAt:  s.now().UTC(),
	}
	if err := s.reactions.Create(ctx, reaction); err != nil {
		return nil, apierror.Internal(err)
	}
	return s.reactionViews(ctx, actor, e.ID)
}

func (s *EchoService) RemoveReaction(ctx context.Context, actor authz.Actor, rawID, rawType string) ([]ReactionView, error) {
	if err := authz.Admit(actor, authz.ReactionDelete); err != nil {
		return nil, err
	}
	viewer, err := s.interactionViewer(ctx, actor)
	if err != nil {
		return nil, err
	}
	e, typ, err := s.reactionTarget(ctx, actor, rawID, rawType)
	if err != nil {
		return nil, err
	}
	if err := requirePublished(e); err != nil {
		return nil, err
	}
	if err := s.reactions.Delete(ctx, e.ID, viewer, typ); err != nil {
		return nil, apierror.Internal(err)
	}
	return s.reactionViews(ctx, actor, e.ID)
}

// Like records the viewer's binary endorsement. Repeating it is idempotent and
// does not notify twice; only a member's first like can notify the author.
func (s *EchoService) Like(ctx context.Context, actor authz.Actor, rawID string) (EchoView, error) {
	if err := authz.Admit(actor, authz.LikeCreate); err != nil {
		return EchoView{}, err
	}
	viewer, err := s.interactionViewer(ctx, actor)
	if err != nil {
		return EchoView{}, err
	}
	e, err := s.readable(ctx, actor, rawID)
	if err != nil {
		return EchoView{}, err
	}
	if err := requirePublished(e); err != nil {
		return EchoView{}, err
	}
	like := entity.Like{
		EchoID:     e.ID,
		UserID:     viewer.UserID,
		VisitorKey: viewer.VisitorKey,
		CreatedAt:  s.now().UTC(),
	}
	created, err := s.likes.Create(ctx, like)
	if err != nil {
		return EchoView{}, apierror.Internal(err)
	}
	if created && viewer.UserID != nil {
		s.bus.Notify(ctx, event.EchoLiked{Echo: e, ActorID: *viewer.UserID})
	}
	return s.view(ctx, actor, e)
}

// Unlike is idempotent: removing a like that is not there is a no-op.
func (s *EchoService) Unlike(ctx context.Context, actor authz.Actor, rawID string) (EchoView, error) {
	if err := authz.Admit(actor, authz.LikeDelete); err != nil {
		return EchoView{}, err
	}
	viewer, err := s.interactionViewer(ctx, actor)
	if err != nil {
		return EchoView{}, err
	}
	e, err := s.readable(ctx, actor, rawID)
	if err != nil {
		return EchoView{}, err
	}
	if err := requirePublished(e); err != nil {
		return EchoView{}, err
	}
	if err := s.likes.Delete(ctx, e.ID, viewer); err != nil {
		return EchoView{}, apierror.Internal(err)
	}
	return s.view(ctx, actor, e)
}

// ListLikes returns the member actors who liked one Echo, newest first, plus
// the Visitor remainder as a count. Visitors are never resolved to accounts
// and never appear as rows.
func (s *EchoService) ListLikes(ctx context.Context, actor authz.Actor, rawID string, pageSize int32, pageToken string) (LikePage, error) {
	e, err := s.readable(ctx, actor, rawID)
	if err != nil {
		return LikePage{}, err
	}
	limit, err := pagination.Limit(pageSize)
	if err != nil {
		return LikePage{}, apierror.InvalidField("page_size", "must not be negative")
	}
	order := pagination.NormalizedSort{By: "created_at", Order: pagination.OrderDesc}
	hash := pagination.Hash(pagination.KindLike, order.TokenOrder(), e.ID.String(), actor.CursorKey())
	token, err := cursor.Decode(pageToken, pagination.KindLike, order.TokenOrder(), hash)
	if err != nil {
		return LikePage{}, apierror.InvalidField("page_token", "page_token does not match the request")
	}
	page, visitors, err := s.likes.ListActors(ctx, e.ID, token.After(), limit)
	if err != nil {
		return LikePage{}, apierror.Internal(err)
	}

	userIDs := make([]entity.UserID, 0, len(page.Items))
	for _, item := range page.Items {
		userIDs = append(userIDs, item.UserID)
	}
	users, err := s.users.GetByIDs(ctx, collection.Unique(userIDs))
	if err != nil {
		return LikePage{}, apierror.Internal(err)
	}
	byID := make(map[entity.UserID]entity.User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	actors := make([]LikeActorView, 0, len(page.Items))
	for _, item := range page.Items {
		u, ok := byID[item.UserID]
		if !ok {
			// The member was purged between the like query and this lookup;
			// the foreign key already removed the row. Skip the stale cursor.
			continue
		}
		actors = append(actors, LikeActorView{User: u, LikedAt: item.LikedAt})
	}

	next := ""
	if page.Next != nil {
		next, err = cursor.Encode(pagination.Token{
			Version:    pagination.Version,
			Kind:       pagination.KindLike,
			Order:      order.TokenOrder(),
			Key:        *page.Next,
			FilterHash: hash,
		})
		if err != nil {
			return LikePage{}, apierror.Internal(err)
		}
	}
	return LikePage{Actors: actors, VisitorCount: visitors, NextPageToken: next}, nil
}

func (s *EchoService) reactionTarget(ctx context.Context, actor authz.Actor, rawID, rawType string) (entity.Echo, entity.ReactionType, error) {
	typ := entity.ReactionType(strings.TrimSpace(rawType))
	if !typ.Valid() {
		return entity.Echo{}, "", apierror.InvalidField("type", "unknown reaction type")
	}
	e, err := s.readable(ctx, actor, rawID)
	if err != nil {
		return entity.Echo{}, "", err
	}
	return e, typ, nil
}

func (s *EchoService) reactionViews(ctx context.Context, actor authz.Actor, id entity.EchoID) ([]ReactionView, error) {
	counts, err := s.reactions.ListCounts(ctx, []entity.EchoID{id}, actorViewer(ctx, actor))
	if err != nil {
		return nil, apierror.Internal(err)
	}
	return reactionViews(counts[id]), nil
}

func (s *EchoService) view(ctx context.Context, actor authz.Actor, e entity.Echo) (EchoView, error) {
	views, err := s.hydrate(ctx, actor, []entity.Echo{e})
	if err != nil {
		return EchoView{}, err
	}
	return views[0], nil
}

// echoReferences are the shared lookup tables for one Echo page. Hydration
// and syndication read the same rows; neither repeats a query per Echo.
type echoReferences struct {
	users map[entity.UserID]entity.User
	files map[entity.FileID]entity.File
	tags  map[entity.TagID]entity.Tag
}

func (s *EchoService) loadReferences(ctx context.Context, echoes []entity.Echo) (echoReferences, error) {
	authorIDs := make([]entity.UserID, 0, len(echoes))
	fileIDs := make([]entity.FileID, 0, len(echoes))
	tagIDs := make([]entity.TagID, 0, len(echoes))
	for _, e := range echoes {
		authorIDs = append(authorIDs, e.AuthorID)
		for _, a := range e.Attachments {
			fileIDs = append(fileIDs, a.FileID)
		}
		tagIDs = append(tagIDs, e.TagIDs...)
	}

	users, err := s.users.GetByIDs(ctx, collection.Unique(authorIDs))
	if err != nil {
		return echoReferences{}, apierror.Internal(err)
	}
	files, err := s.files.GetByIDs(ctx, collection.Unique(fileIDs))
	if err != nil {
		return echoReferences{}, apierror.Internal(err)
	}
	tags, err := s.tags.GetByIDs(ctx, collection.Unique(tagIDs))
	if err != nil {
		return echoReferences{}, apierror.Internal(err)
	}

	refs := echoReferences{
		users: make(map[entity.UserID]entity.User, len(users)),
		files: make(map[entity.FileID]entity.File, len(files)),
		tags:  make(map[entity.TagID]entity.Tag, len(tags)),
	}
	for _, u := range users {
		refs.users[u.ID] = u
	}
	for _, f := range files {
		refs.files[f.ID] = f
	}
	for _, t := range tags {
		refs.tags[t.ID] = t
	}
	return refs, nil
}

func (s *EchoService) hydrate(ctx context.Context, actor authz.Actor, echoes []entity.Echo) ([]EchoView, error) {
	if len(echoes) == 0 {
		return []EchoView{}, nil
	}

	echoIDs := make([]entity.EchoID, 0, len(echoes))
	for _, e := range echoes {
		echoIDs = append(echoIDs, e.ID)
	}

	refs, err := s.loadReferences(ctx, echoes)
	if err != nil {
		return nil, err
	}
	usage, err := s.tags.UsageCounts(ctx, viewerOf(actor))
	if err != nil {
		return nil, apierror.Internal(err)
	}

	reactions, err := s.reactions.ListCounts(ctx, echoIDs, actorViewer(ctx, actor))
	if err != nil {
		return nil, apierror.Internal(err)
	}
	likes, err := s.likes.ListCounts(ctx, echoIDs, actorViewer(ctx, actor))
	if err != nil {
		return nil, apierror.Internal(err)
	}
	commentCounts, err := s.comments.ListCounts(ctx, echoIDs)
	if err != nil {
		return nil, apierror.Internal(err)
	}

	views := make([]EchoView, 0, len(echoes))
	for _, e := range echoes {
		user, ok := refs.users[e.AuthorID]
		if !ok {
			return nil, apierror.Internal(fmt.Errorf("service: echo %s has no author", e.ID.Format()))
		}
		attachments := append([]entity.Attachment(nil), e.Attachments...)
		sort.Slice(attachments, func(i, j int) bool { return attachments[i].Position < attachments[j].Position })
		attachmentViews := make([]EchoAttachmentView, 0, len(attachments))
		for _, a := range attachments {
			f, ok := refs.files[a.FileID]
			if !ok {
				return nil, apierror.Internal(fmt.Errorf("service: echo %s references missing file %s", e.ID.Format(), a.FileID.Format()))
			}
			attachmentViews = append(attachmentViews, EchoAttachmentView{File: f, Position: a.Position, IsCover: a.IsCover})
		}
		tags := make([]TagView, 0, len(e.TagIDs))
		for _, id := range e.TagIDs {
			t, ok := refs.tags[id]
			if !ok {
				return nil, apierror.Internal(fmt.Errorf("service: echo %s references missing tag %s", e.ID.Format(), id.Format()))
			}
			tags = append(tags, TagView{Tag: t, UsageCount: usage[id]})
		}
		views = append(views, EchoView{
			Echo:         e,
			Username:     user.Username,
			Nickname:     user.Nickname,
			AvatarFileID: user.AvatarFileID,
			Attachments:  attachmentViews,
			Tags:         tags,
			Reactions:    reactionViews(reactions[e.ID]),
			Likes:        likes[e.ID],
			CommentCount: commentCounts[e.ID],
		})
	}
	return views, nil
}

func (s *EchoService) build(ctx context.Context, actor authz.Actor, in EchoInput, existing *entity.Echo, now time.Time) (entity.Echo, error) {
	content := strings.TrimSpace(in.Content)
	var e entity.Echo
	if existing == nil {
		e = entity.NewEcho(entity.EchoID(uuid.NewV7()), actor.UserID(), now)
		e.CreatedAt = now
		e.UpdatedAt = now
		if in.CreatedAt != nil && !in.CreatedAt.IsZero() {
			e.CreatedAt = in.CreatedAt.UTC()
			e.UpdatedAt = e.CreatedAt
		}
	} else {
		e = *existing
		e.UpdatedAt = now
	}
	replace := func(field string) bool { return in.Mask == nil || maskContains(in.Mask, field) }

	kind := entity.EchoKind(strings.TrimSpace(in.Kind))
	if existing == nil {
		if !kind.Valid() {
			return entity.Echo{}, apierror.InvalidField("kind", "must be echo or article")
		}
		e.Kind = kind
		if e.IsArticle() {
			e.Status = entity.EchoStatusDraft
			e.PublishedAt = nil
		} else {
			e.Status = entity.EchoStatusPublished
			published := now
			e.PublishedAt = &published
		}
	} else if kind != "" && kind != e.Kind {
		return entity.Echo{}, apierror.InvalidField("kind", "kind is immutable")
	}

	title := strings.TrimSpace(in.Title)
	if existing == nil || replace("title") {
		e.Title = title
	}
	if !e.IsArticle() && e.Title != "" {
		return entity.Echo{}, apierror.InvalidField("title", "only an article carries a title")
	}
	if e.IsArticle() && e.Status == entity.EchoStatusPublished && e.Title == "" {
		return entity.Echo{}, apierror.InvalidField("title", "a published article needs a title")
	}

	if existing == nil || replace("content") {
		e.Content = content
	}

	layout := entity.Layout(strings.TrimSpace(in.Layout))
	if layout == "" {
		layout = entity.DefaultLayout
	}
	if !layout.Valid() {
		return entity.Echo{}, apierror.InvalidField("layout", "unknown layout")
	}
	if existing == nil || replace("layout") {
		e.Layout = layout
	}

	visibility := entity.Visibility(strings.TrimSpace(in.Visibility))
	if visibility == "" {
		visibility = entity.DefaultVisibility
	}
	if !visibility.Valid() {
		return entity.Echo{}, apierror.InvalidField("visibility", "unknown visibility")
	}
	if existing == nil || replace("visibility") {
		e.Visibility = visibility
	}

	if existing == nil || replace("attachments") {
		attachments, err := s.attachments(ctx, actor, in.Attachments, e.AuthorID, e.Kind)
		if err != nil {
			return entity.Echo{}, err
		}
		e.Attachments = attachments
	}

	if existing == nil || replace("tags") {
		tagIDs, err := s.tagIDs(ctx, in.TagIDs)
		if err != nil {
			return entity.Echo{}, err
		}
		e.TagIDs = tagIDs
	}

	if existing == nil || replace("extension") {
		extension, err := normalizeExtension(in.Extension)
		if err != nil {
			return entity.Echo{}, err
		}
		e.Extension = extension
	}

	if e.IsArticle() {
		if e.Status == entity.EchoStatusPublished && !e.ArticleComplete() {
			return entity.Echo{}, apierror.InvalidField("content", "a published article needs a title and content")
		}
	} else if e.Empty() {
		return entity.Echo{}, apierror.InvalidField("content", "echo has no content")
	}
	if err := e.ValidateLifecycle(); err != nil {
		return entity.Echo{}, apierror.Internal(err)
	}
	return e, nil
}

func (s *EchoService) attachments(ctx context.Context, actor authz.Actor, in []EchoAttachmentInput, author entity.UserID, kind entity.EchoKind) ([]entity.Attachment, error) {
	if len(in) == 0 {
		return nil, nil
	}
	type candidate struct {
		id       entity.FileID
		position int
		cover    bool
	}
	candidates := make([]candidate, 0, len(in))
	positions := make(map[int]struct{}, len(in))
	for i, item := range in {
		id, ok := entity.ParseFileID(strings.TrimSpace(item.FileID))
		if !ok {
			return nil, apierror.InvalidField(fmt.Sprintf("echo_files[%d].file_id", i), "invalid file id")
		}
		if item.Position < 0 {
			return nil, apierror.InvalidField(fmt.Sprintf("echo_files[%d].position", i), "must not be negative")
		}
		if item.IsCover && kind != entity.EchoKindArticle {
			return nil, apierror.InvalidField(fmt.Sprintf("echo_files[%d].is_cover", i), "only an article has a cover")
		}
		pos := int(item.Position)
		if _, ok := positions[pos]; ok {
			return nil, apierror.InvalidField("echo_files", "position must be unique")
		}
		positions[pos] = struct{}{}
		candidates = append(candidates, candidate{id: id, position: pos, cover: item.IsCover})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].position < candidates[j].position })

	ids := make([]entity.FileID, 0, len(candidates))
	seen := make(map[entity.FileID]struct{}, len(candidates))
	for _, c := range candidates {
		if _, ok := seen[c.id]; ok {
			return nil, apierror.InvalidField("echo_files", "file_id must be unique")
		}
		seen[c.id] = struct{}{}
		ids = append(ids, c.id)
	}

	files, err := s.files.GetByIDs(ctx, ids)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	fileByID := make(map[entity.FileID]entity.File, len(files))
	for _, f := range files {
		fileByID[f.ID] = f
	}
	pair := livePhotoPair(ids, fileByID)

	covers := 0
	for _, c := range candidates {
		if c.cover {
			covers++
		}
	}
	if covers > 1 {
		return nil, apierror.InvalidField("attachments", "at most one cover is allowed")
	}
	category := ""
	heavy := 0
	out := make([]entity.Attachment, 0, len(candidates))
	for _, c := range candidates {
		f, ok := fileByID[c.id]
		if !ok {
			return nil, apierror.InvalidField("echo_files", "file not found")
		}
		if f.Status() != entity.StatusActive {
			return nil, apierror.InvalidField("echo_files", "file is not finalized")
		}
		if f.UploaderID != author || f.UploaderID != actor.UserID() {
			return nil, apierror.PermissionDenied(apierror.ReasonPermissionDenied, "file belongs to another user")
		}
		mediaKind := fileKind(f.MIMEType)
		if c.cover && mediaKind != "image" {
			return nil, apierror.InvalidField("attachments", "cover must be an image")
		}
		if category == "" {
			category = mediaKind
		} else if category != mediaKind && !pair {
			return nil, apierror.InvalidField("echo_files", "attachments must share one media category")
		}
		if mediaKind == "audio" || mediaKind == "video" {
			heavy++
			if heavy > 1 {
				return nil, apierror.InvalidField("echo_files", "at most one audio or video attachment")
			}
		}
		out = append(out, entity.Attachment{FileID: c.id, Position: c.position, IsCover: c.cover})
	}
	// Renumber to a dense order so rendering never depends on client gaps.
	for i := range out {
		out[i].Position = i
	}
	return out, nil
}

// livePhotoPair reports whether the attachments are one Apple Live Photo: a
// still and its clip, both tagged as the same pair.
func livePhotoPair(ids []entity.FileID, files map[entity.FileID]entity.File) bool {
	if len(ids) != 2 {
		return false
	}
	var still, clip *entity.MotionMeta
	for _, id := range ids {
		f, ok := files[id]
		if !ok || f.Meta == nil {
			return false
		}
		motion := f.Meta.MotionMeta()
		if motion == nil || motion.Family != entity.MotionFamilyPair {
			return false
		}
		switch fileKind(f.MIMEType) {
		case "image":
			if still != nil || motion.Role != entity.MotionRoleStill {
				return false
			}
			still = motion
		case "video":
			if clip != nil || motion.Role != entity.MotionRoleVideo {
				return false
			}
			clip = motion
		default:
			return false
		}
	}
	return still != nil && clip != nil && still.GroupID != "" && still.GroupID == clip.GroupID
}

func (s *EchoService) tagIDs(ctx context.Context, in []string) ([]entity.TagID, error) {
	ids, err := parseEchoTagIDs(in)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	tags, err := s.tags.GetByIDs(ctx, ids)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	if len(tags) != len(ids) {
		return nil, apierror.InvalidField("tag_ids", "tag not found")
	}
	return ids, nil
}

func (s *EchoService) tagView(ctx context.Context, actor authz.Actor, tag entity.Tag) (TagView, error) {
	usage, err := s.tags.UsageCounts(ctx, viewerOf(actor))
	if err != nil {
		return TagView{}, apierror.Internal(err)
	}
	return TagView{Tag: tag, UsageCount: usage[tag.ID]}, nil
}

func (s *EchoService) readable(ctx context.Context, actor authz.Actor, rawID string) (entity.Echo, error) {
	id, ok := entity.ParseEchoID(strings.TrimSpace(rawID))
	if !ok {
		return entity.Echo{}, apierror.InvalidField("id", "invalid echo id")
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

func (s *EchoService) editable(ctx context.Context, actor authz.Actor, rawID string) (entity.Echo, error) {
	if err := authz.Admit(actor, authz.EchoUpdate); err != nil {
		return entity.Echo{}, err
	}
	id, ok := entity.ParseEchoID(strings.TrimSpace(rawID))
	if !ok {
		return entity.Echo{}, apierror.InvalidField("id", "invalid echo id")
	}
	e, err := s.echoes.Get(ctx, id)
	if err != nil {
		return entity.Echo{}, echoError(err, id)
	}
	if err := authz.Authorize(actor, authz.EchoUpdate, authz.EchoResource(e)); err != nil {
		return entity.Echo{}, err
	}
	return e, nil
}

func (s *EchoService) deletable(ctx context.Context, actor authz.Actor, rawID string) (entity.Echo, error) {
	if err := authz.Admit(actor, authz.EchoDelete); err != nil {
		return entity.Echo{}, err
	}
	id, ok := entity.ParseEchoID(strings.TrimSpace(rawID))
	if !ok {
		return entity.Echo{}, apierror.InvalidField("id", "invalid echo id")
	}
	e, err := s.echoes.Get(ctx, id)
	if err != nil {
		return entity.Echo{}, echoError(err, id)
	}
	if err := authz.Authorize(actor, authz.EchoDelete, authz.EchoResource(e)); err != nil {
		return entity.Echo{}, err
	}
	return e, nil
}

func echoError(err error, id entity.EchoID) error {
	if errors.Is(err, entity.ErrNotFound) {
		return apierror.NotFound("echo", id.Format())
	}
	if errors.Is(err, entity.ErrConflict) || errors.Is(err, entity.ErrDuplicate) {
		return apierror.Aborted(apierror.ReasonConflict, "echo was modified; reload and retry")
	}
	if errors.Is(err, entity.ErrFileOwnerConflict) {
		return apierror.AlreadyExists("file_attachment", id.Format())
	}
	return apierror.Internal(err)
}

func reactionViews(counts []ReactionCount) []ReactionView {
	order := make(map[entity.ReactionType]int, len(entity.ReactionCatalog()))
	for i, item := range entity.ReactionCatalog() {
		order[item.Type] = i
	}
	out := make([]ReactionView, 0, len(counts))
	for _, c := range counts {
		emoji, ok := c.Type.Emoji()
		if !ok {
			continue
		}
		out = append(out, ReactionView{Type: c.Type, Emoji: emoji, Count: c.Count, Reacted: c.Reacted})
	}
	sort.Slice(out, func(i, j int) bool {
		oi, okI := order[out[i].Type]
		oj, okJ := order[out[j].Type]
		if okI != okJ {
			return okI
		}
		return oi < oj
	})
	return out
}

func normalizeExtension(in *EchoExtensionInput) (*entity.EchoExtension, error) {
	if in == nil {
		return nil, nil
	}
	typ := entity.ExtensionType(strings.TrimSpace(in.Type))
	if typ == "" {
		if in.Payload == nil {
			return nil, nil
		}
		return nil, apierror.InvalidField("extension.type", "type is required when payload is set")
	}
	// Accept the historical spelling without making it a second stored type.
	if typ == "githubproj" {
		typ = entity.ExtensionGitHubProject
	}
	required, ok := extensionFields[typ]
	if !ok {
		return nil, apierror.InvalidField("extension.type", "unknown extension type")
	}
	if in.Payload == nil {
		return nil, apierror.InvalidField("extension.payload", "payload is required")
	}
	for _, field := range required {
		if !hasString(in.Payload, field) {
			return nil, apierror.InvalidField("extension.payload."+field, "required")
		}
	}
	if typ == entity.ExtensionLocation {
		lat, ok := number(in.Payload["latitude"])
		if !ok || lat < -90 || lat > 90 {
			return nil, apierror.InvalidField("extension.payload.latitude", "must be between -90 and 90")
		}
		lng, ok := number(in.Payload["longitude"])
		if !ok || lng < -180 || lng > 180 {
			return nil, apierror.InvalidField("extension.payload.longitude", "must be between -180 and 180")
		}
	}
	schemaVersion := in.SchemaVersion
	if schemaVersion == 0 {
		schemaVersion = 1
	}
	if schemaVersion < 1 {
		return nil, apierror.InvalidField("extension.schema_version", "must be at least 1")
	}
	payload, err := json.Marshal(in.Payload)
	if err != nil {
		return nil, apierror.InvalidField("extension.payload", "must be a JSON object")
	}
	return &entity.EchoExtension{
		Type:          typ,
		SchemaVersion: int(schemaVersion),
		Payload:       payload,
	}, nil
}

var extensionFields = map[entity.ExtensionType][]string{
	entity.ExtensionMusic:         {"url"},
	entity.ExtensionVideo:         {"videoId"},
	entity.ExtensionGitHubProject: {"repoUrl"},
	entity.ExtensionWebsite:       {"title", "site"},
	entity.ExtensionLocation:      {"placeholder"},
	entity.ExtensionTweet:         {"url"},
}

func hasString(payload map[string]any, key string) bool {
	v, ok := payload[key]
	if !ok {
		return false
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func cleanTagName(raw string) (string, error) {
	name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
	if name == "" {
		return "", apierror.InvalidField("name", "name is required")
	}
	if utf8.RuneCountInString(name) > maxEchoTagName {
		return "", apierror.InvalidField("name", "name is too long")
	}
	for _, r := range name {
		if r < 0x20 || strings.ContainsRune(`<>"'&`, r) {
			return "", apierror.InvalidField("name", "name contains unsupported characters")
		}
	}
	return name, nil
}

func parseEchoTagIDs(in []string) ([]entity.TagID, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if len(in) > maxEchoTags {
		return nil, apierror.InvalidField("tag_ids", "at most 20 tags are allowed")
	}
	out := make([]entity.TagID, 0, len(in))
	seen := make(map[entity.TagID]struct{}, len(in))
	for i, raw := range in {
		id, ok := entity.ParseTagID(strings.TrimSpace(raw))
		if !ok {
			return nil, apierror.InvalidField(fmt.Sprintf("tag_ids[%d]", i), "invalid tag id")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

func parseEchoKind(raw string) (*entity.EchoKind, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	kind := entity.EchoKind(raw)
	if !kind.Valid() {
		return nil, apierror.InvalidField("kind", "must be echo or article")
	}
	return &kind, nil
}

func kindKey(kind *entity.EchoKind) string {
	if kind == nil {
		return ""
	}
	return string(*kind)
}

func statusKey(status entity.EchoStatus) string {
	return string(status)
}

func parseEchoVisibility(raw string) (*entity.Visibility, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	v := entity.Visibility(raw)
	if !v.Valid() {
		return nil, apierror.InvalidField("visibility", "unknown visibility")
	}
	return &v, nil
}

func fileKind(mime string) string {
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "audio/"):
		return "audio"
	case strings.HasPrefix(mime, "video/"):
		return "video"
	default:
		return "document"
	}
}

func viewerOf(actor authz.Actor) *entity.UserID {
	if !actor.Authenticated() {
		return nil
	}
	id := actor.UserID()
	return &id
}

// actorViewer resolves the interaction identity: an authenticated member wins
// over any browser cookie, and an anonymous request carries the signed
// Visitor key from the middleware. The two are never merged.
func actorViewer(ctx context.Context, actor authz.Actor) Viewer {
	if id := viewerOf(actor); id != nil {
		return Viewer{UserID: id}
	}
	key, _ := visitor.KeyFromContext(ctx)
	return Viewer{VisitorKey: key}
}

func (s *EchoService) interactionViewer(ctx context.Context, actor authz.Actor) (Viewer, error) {
	viewer := actorViewer(ctx, actor)
	if viewer.Empty() {
		return Viewer{}, apierror.Unauthenticated("visitor identity is required")
	}
	return viewer, nil
}

func joinTagIDs(ids []entity.TagID) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, id.String())
	}
	sort.Strings(parts)
	return strings.Join(parts, "\x00")
}

func visibilityKey(v *entity.Visibility) string {
	if v == nil {
		return ""
	}
	return string(*v)
}

func timeKey(t *time.Time) string {
	if t == nil {
		return ""
	}
	return strconv.FormatInt(t.UnixMilli(), 10)
}

// maskContains reports whether the mask selects field. A path may use either
// the protobuf snake_case spelling or the JSON camelCase one.
func maskContains(paths []string, field string) bool {
	for _, p := range paths {
		if fieldPath(p) == field {
			return true
		}
	}
	return false
}
