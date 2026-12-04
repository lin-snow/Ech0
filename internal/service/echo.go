package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/pagination"
	"github.com/lin-snow/ech0/internal/repository"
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
	echoes    *repository.Echoes
	tags      *repository.Tags
	reactions *repository.Reactions
	files     *repository.Files
	users     *repository.Users
	bus       *eventbus.Bus
	now       func() time.Time
}

func NewEchoService(
	echoes *repository.Echoes,
	tags *repository.Tags,
	reactions *repository.Reactions,
	files *repository.Files,
	users *repository.Users,
	bus *eventbus.Bus,
) *EchoService {
	switch {
	case echoes == nil:
		panic("service: echo repository is required")
	case tags == nil:
		panic("service: tag repository is required")
	case reactions == nil:
		panic("service: reaction repository is required")
	case files == nil:
		panic("service: file repository is required")
	case users == nil:
		panic("service: user repository is required")
	}
	return &EchoService{
		echoes:    echoes,
		tags:      tags,
		reactions: reactions,
		files:     files,
		users:     users,
		bus:       bus,
		now:       time.Now,
	}
}

type EchoAttachmentInput struct {
	FileID   string
	Position int32
}

type EchoExtensionInput struct {
	Type          string
	SchemaVersion int32
	Payload       map[string]any
}

type EchoInput struct {
	Content     string
	Layout      string
	Visibility  string
	Attachments []EchoAttachmentInput
	TagIDs      []string
	Extension   *EchoExtensionInput
	CreatedAt   *time.Time
}

type EchoListInput struct {
	PageSize   int32
	PageToken  string
	Search     string
	TagIDs     []string
	SortBy     string
	SortOrder  string
	DateFrom   *time.Time
	DateTo     *time.Time
	Visibility string
	Mine       bool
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

// EchoView is the read shape: the Echo plus resolved references. Nothing in
// here is stored on the Echo row.
type EchoView struct {
	Echo      entity.Echo
	Username  string
	Files     []entity.File
	Tags      []TagView
	Reactions []ReactionView
}

type EchoPage struct {
	Items         []EchoView
	NextPageToken string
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
	if err := s.echoes.Create(ctx, e); err != nil {
		return EchoView{}, echoError(err, e.ID)
	}
	s.notify(ctx, event.EchoCreated{Echo: e})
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
	want := e.Version
	if expected != nil {
		want = *expected
	}
	if want == 0 {
		return EchoView{}, apierror.InvalidField("expected_version", "must be at least 1")
	}
	if err := s.echoes.Update(ctx, next, want, now); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return EchoView{}, apierror.Aborted(apierror.ReasonConflict, "echo was modified; reload and retry")
		}
		return EchoView{}, echoError(err, next.ID)
	}
	next.Version = want + 1
	next.UpdatedAt = now
	s.notify(ctx, event.EchoUpdated{Echo: next})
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
	s.notify(ctx, event.EchoUpdated{Echo: next})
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
	s.notify(ctx, event.EchoUpdated{Echo: next})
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
	_, err := s.attachments(ctx, actor, in, e.AuthorID)
	return err
}

func (s *EchoService) Delete(ctx context.Context, actor authz.Actor, rawID string) error {
	e, err := s.deletable(ctx, actor, rawID)
	if err != nil {
		return err
	}
	if err := s.echoes.Delete(ctx, e.ID); err != nil {
		return echoError(err, e.ID)
	}
	s.notify(ctx, event.EchoDeleted{Echo: e})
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
	sortBy := strings.ToLower(strings.TrimSpace(in.SortBy))
	if sortBy != "" && sortBy != "created_at" {
		return EchoPage{}, apierror.InvalidField("sort_by", "only created_at is supported")
	}
	order := pagination.NormalizedSort{By: "created_at", Order: pagination.OrderDesc}
	switch strings.ToLower(strings.TrimSpace(in.SortOrder)) {
	case "", "desc":
	case "asc":
		order.Order = pagination.OrderAsc
	default:
		return EchoPage{}, apierror.InvalidField("sort_order", "must be asc or desc")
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
	if in.DateFrom != nil && in.DateTo != nil && in.DateFrom.After(*in.DateTo) {
		return EchoPage{}, apierror.InvalidField("date_from", "must not be after date_to")
	}
	if in.Mine && !actor.Authenticated() {
		return EchoPage{}, apierror.Unauthenticated("sign in to list your echoes")
	}

	viewer := viewerOf(actor)
	var author *entity.UserID
	if in.Mine {
		id := actor.UserID()
		author = &id
	}

	hash := pagination.Hash(
		pagination.KindEcho,
		order.TokenOrder(),
		scopeKey(actor),
		search,
		joinTagIDs(tagIDs),
		visibilityKey(visibility),
		boolKey(in.Mine),
		timeKey(in.DateFrom),
		timeKey(in.DateTo),
	)
	token, err := pagination.Decode(in.PageToken, pagination.KindEcho, order.TokenOrder(), hash)
	if err != nil {
		return EchoPage{}, apierror.InvalidField("page_token", "page_token does not match the request")
	}

	echoes, err := s.echoes.Page(ctx, repository.EchoFilter{
		ViewerID:      viewer,
		Authenticated: actor.Authenticated(),
		AuthorID:      author,
		Visibility:    visibility,
		Search:        search,
		TagIDs:        tagIDs,
		From:          in.DateFrom,
		To:            in.DateTo,
		Desc:          order.Order == pagination.OrderDesc,
		After:         token.After(),
		Limit:         limit + 1,
	})
	if err != nil {
		return EchoPage{}, apierror.Internal(err)
	}

	next := ""
	if len(echoes) > limit {
		echoes = echoes[:limit]
		last := echoes[len(echoes)-1]
		next, err = pagination.Encode(pagination.Token{
			Version:    pagination.Version,
			Kind:       pagination.KindEcho,
			Order:      order.TokenOrder(),
			Key:        pagination.Key{Sort: last.CreatedAt.UnixNano(), ID: last.ID.String()},
			FilterHash: hash,
		})
		if err != nil {
			return EchoPage{}, apierror.Internal(err)
		}
	}
	items, err := s.hydrate(ctx, actor, echoes)
	if err != nil {
		return EchoPage{}, err
	}
	return EchoPage{Items: items, NextPageToken: next}, nil
}

func (s *EchoService) Random(ctx context.Context, actor authz.Actor) (EchoView, error) {
	if err := authz.Admit(actor, authz.EchoRead); err != nil {
		return EchoView{}, err
	}
	e, err := s.echoes.Random(ctx, repository.EchoFilter{
		ViewerID:      viewerOf(actor),
		Authenticated: actor.Authenticated(),
	})
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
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
	rows, err := s.tags.List(ctx, viewerOf(actor), actor.Authenticated())
	if err != nil {
		return nil, apierror.Internal(err)
	}
	out := make([]TagView, 0, len(rows))
	for _, row := range rows {
		out = append(out, TagView{Tag: row.Tag, UsageCount: row.Count})
	}
	return out, nil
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
	} else if !errors.Is(err, repository.ErrNotFound) {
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
		} else if !errors.Is(err, repository.ErrConflict) {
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
		if errors.Is(err, repository.ErrNotFound) {
			return apierror.NotFound("tag", id.Format())
		}
		return apierror.Internal(err)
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
	e, typ, err := s.reactionTarget(ctx, actor, rawID, rawType)
	if err != nil {
		return nil, err
	}
	reaction := entity.Reaction{
		Base:   entity.Base[entity.ReactionID]{ID: entity.ReactionID(uuid.NewV7()), CreatedAt: s.now().UTC()},
		UserID: actor.UserID(),
		EchoID: e.ID,
		Type:   typ,
	}
	if err := s.reactions.Add(ctx, reaction); err != nil {
		return nil, apierror.Internal(err)
	}
	return s.reactionViews(ctx, actor, e.ID)
}

func (s *EchoService) RemoveReaction(ctx context.Context, actor authz.Actor, rawID, rawType string) ([]ReactionView, error) {
	if err := authz.Admit(actor, authz.ReactionDelete); err != nil {
		return nil, err
	}
	e, typ, err := s.reactionTarget(ctx, actor, rawID, rawType)
	if err != nil {
		return nil, err
	}
	if err := s.reactions.Remove(ctx, e.ID, actor.UserID(), typ); err != nil {
		return nil, apierror.Internal(err)
	}
	return s.reactionViews(ctx, actor, e.ID)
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
	counts, err := s.reactions.CountsFor(ctx, []entity.EchoID{id}, viewerOf(actor))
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

func (s *EchoService) hydrate(ctx context.Context, actor authz.Actor, echoes []entity.Echo) ([]EchoView, error) {
	if len(echoes) == 0 {
		return []EchoView{}, nil
	}

	authorIDs := make([]entity.UserID, 0, len(echoes))
	fileIDs := make([]entity.FileID, 0, len(echoes))
	tagIDs := make([]entity.TagID, 0, len(echoes))
	echoIDs := make([]entity.EchoID, 0, len(echoes))
	for _, e := range echoes {
		authorIDs = append(authorIDs, e.AuthorID)
		echoIDs = append(echoIDs, e.ID)
		for _, a := range e.Attachments {
			fileIDs = append(fileIDs, a.FileID)
		}
		tagIDs = append(tagIDs, e.TagIDs...)
	}

	users, err := s.users.GetMany(ctx, uniqueIDs(authorIDs))
	if err != nil {
		return nil, apierror.Internal(err)
	}
	userByID := make(map[entity.UserID]entity.User, len(users))
	for _, u := range users {
		userByID[u.ID] = u
	}

	files, err := s.files.GetMany(ctx, uniqueIDs(fileIDs))
	if err != nil {
		return nil, apierror.Internal(err)
	}
	fileByID := make(map[entity.FileID]entity.File, len(files))
	for _, f := range files {
		fileByID[f.ID] = f
	}

	tags, err := s.tags.GetMany(ctx, uniqueIDs(tagIDs))
	if err != nil {
		return nil, apierror.Internal(err)
	}
	tagByID := make(map[entity.TagID]entity.Tag, len(tags))
	for _, t := range tags {
		tagByID[t.ID] = t
	}
	usage, err := s.tags.UsageCounts(ctx, viewerOf(actor), actor.Authenticated())
	if err != nil {
		return nil, apierror.Internal(err)
	}

	reactions, err := s.reactions.CountsFor(ctx, echoIDs, viewerOf(actor))
	if err != nil {
		return nil, apierror.Internal(err)
	}

	views := make([]EchoView, 0, len(echoes))
	for _, e := range echoes {
		user, ok := userByID[e.AuthorID]
		if !ok {
			return nil, apierror.Internal(fmt.Errorf("service: echo %s has no author", e.ID.Format()))
		}
		attachments := append([]entity.Attachment(nil), e.Attachments...)
		sort.Slice(attachments, func(i, j int) bool { return attachments[i].Position < attachments[j].Position })
		files := make([]entity.File, 0, len(attachments))
		for _, a := range attachments {
			f, ok := fileByID[a.FileID]
			if !ok {
				return nil, apierror.Internal(fmt.Errorf("service: echo %s references missing file %s", e.ID.Format(), a.FileID.Format()))
			}
			files = append(files, f)
		}
		tags := make([]TagView, 0, len(e.TagIDs))
		for _, id := range e.TagIDs {
			t, ok := tagByID[id]
			if !ok {
				return nil, apierror.Internal(fmt.Errorf("service: echo %s references missing tag %s", e.ID.Format(), id.Format()))
			}
			tags = append(tags, TagView{Tag: t, UsageCount: usage[id]})
		}
		views = append(views, EchoView{
			Echo:      e,
			Username:  user.Username,
			Files:     files,
			Tags:      tags,
			Reactions: reactionViews(reactions[e.ID]),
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
	e.Content = content

	layout := entity.Layout(strings.TrimSpace(in.Layout))
	if layout == "" {
		layout = entity.DefaultLayout
	}
	if !layout.Valid() {
		return entity.Echo{}, apierror.InvalidField("layout", "unknown layout")
	}
	e.Layout = layout

	visibility := entity.Visibility(strings.TrimSpace(in.Visibility))
	if visibility == "" {
		visibility = entity.DefaultVisibility
	}
	if !visibility.Valid() {
		return entity.Echo{}, apierror.InvalidField("visibility", "unknown visibility")
	}
	e.Visibility = visibility

	attachments, err := s.attachments(ctx, actor, in.Attachments, e.AuthorID)
	if err != nil {
		return entity.Echo{}, err
	}
	e.Attachments = attachments

	tagIDs, err := s.tagIDs(ctx, in.TagIDs)
	if err != nil {
		return entity.Echo{}, err
	}
	e.TagIDs = tagIDs

	extension, err := normalizeExtension(in.Extension)
	if err != nil {
		return entity.Echo{}, err
	}
	e.Extension = extension

	if e.Empty() {
		return entity.Echo{}, apierror.InvalidField("content", "echo has no content")
	}
	return e, nil
}

func (s *EchoService) attachments(ctx context.Context, actor authz.Actor, in []EchoAttachmentInput, author entity.UserID) ([]entity.Attachment, error) {
	if len(in) == 0 {
		return nil, nil
	}
	type candidate struct {
		id       entity.FileID
		position int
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
		pos := int(item.Position)
		if _, ok := positions[pos]; ok {
			return nil, apierror.InvalidField("echo_files", "position must be unique")
		}
		positions[pos] = struct{}{}
		candidates = append(candidates, candidate{id: id, position: pos})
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

	files, err := s.files.GetMany(ctx, ids)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	fileByID := make(map[entity.FileID]entity.File, len(files))
	for _, f := range files {
		fileByID[f.ID] = f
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
		kind := fileKind(f.MIMEType)
		if category == "" {
			category = kind
		} else if category != kind {
			return nil, apierror.InvalidField("echo_files", "attachments must share one media category")
		}
		if kind == "audio" || kind == "video" {
			heavy++
			if heavy > 1 {
				return nil, apierror.InvalidField("echo_files", "at most one audio or video attachment")
			}
		}
		out = append(out, entity.Attachment{FileID: c.id, Position: c.position})
	}
	// Renumber to a dense order so rendering never depends on client gaps.
	for i := range out {
		out[i].Position = i
	}
	return out, nil
}

func (s *EchoService) tagIDs(ctx context.Context, in []string) ([]entity.TagID, error) {
	ids, err := parseEchoTagIDs(in)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	tags, err := s.tags.GetMany(ctx, ids)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	if len(tags) != len(ids) {
		return nil, apierror.InvalidField("tag_ids", "tag not found")
	}
	return ids, nil
}

func (s *EchoService) tagView(ctx context.Context, actor authz.Actor, tag entity.Tag) (TagView, error) {
	usage, err := s.tags.UsageCounts(ctx, viewerOf(actor), actor.Authenticated())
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

func (s *EchoService) notify(ctx context.Context, evt any) {
	if s.bus != nil {
		s.bus.Notify(ctx, evt)
	}
}

func echoError(err error, id entity.EchoID) error {
	if errors.Is(err, repository.ErrNotFound) {
		return apierror.NotFound("echo", id.Format())
	}
	if errors.Is(err, repository.ErrConflict) {
		return apierror.Aborted(apierror.ReasonConflict, "echo was modified; reload and retry")
	}
	if errors.Is(err, repository.ErrFileOwnerConflict) {
		return apierror.AlreadyExists("file_attachment", id.Format())
	}
	return apierror.Internal(err)
}

func reactionViews(counts []repository.ReactionCount) []ReactionView {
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

func uniqueIDs[T comparable](in []T) []T {
	seen := make(map[T]struct{}, len(in))
	out := make([]T, 0, len(in))
	for _, id := range in {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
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

func boolKey(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func timeKey(t *time.Time) string {
	if t == nil {
		return ""
	}
	return strconv.FormatInt(t.UnixNano(), 10)
}
