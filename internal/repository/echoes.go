package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/internal/pagination"
)

// Echoes is the timeline aggregate. One transaction writes the Echo row and
// its attachment, tag, and extension rows; the links belong to the Echo and
// die with it.
type Echoes struct{ kernel }

func (r *Echoes) Create(ctx context.Context, e entity.Echo) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		params := sqlcgen.CreateEchoParams{
			ID:         e.ID.String(),
			AuthorID:   e.AuthorID.String(),
			Kind:       string(e.Kind),
			Title:      e.Title,
			Content:    e.Content,
			Status:     string(e.Status),
			Layout:     string(e.Layout),
			Visibility: string(e.Visibility),
			Version:    int64(e.Version),
			CreatedAt:  e.CreatedAt.UnixMilli(),
			UpdatedAt:  e.UpdatedAt.UnixMilli(),
		}
		if e.PublishedAt != nil {
			ms := e.PublishedAt.UnixMilli()
			params.PublishedAt = &ms
		}
		if err := q.CreateEcho(ctx, params); err != nil {
			return wrap(err)
		}
		return insertLinks(ctx, q, e)
	})
}

func (r *Echoes) Get(ctx context.Context, id entity.EchoID) (entity.Echo, error) {
	row, err := r.q.GetEcho(ctx, id.String())
	if err != nil {
		return entity.Echo{}, wrap(err)
	}
	e, err := echoFromRow(row)
	if err != nil {
		return entity.Echo{}, err
	}
	echoes := []entity.Echo{e}
	if err := r.loadLinks(ctx, echoes); err != nil {
		return entity.Echo{}, err
	}
	return echoes[0], nil
}

// GetAccess returns only the fields needed to authorize a file read. It avoids
// hydrating an Echo aggregate on every media request.
func (r *Echoes) GetAccess(ctx context.Context, id entity.EchoID) (entity.Echo, error) {
	row, err := r.q.GetEchoAccess(ctx, id.String())
	if err != nil {
		return entity.Echo{}, wrap(err)
	}
	author, ok := entity.ParseUserID(row.AuthorID)
	if !ok {
		return entity.Echo{}, fmt.Errorf("repository: bad user id %q", row.AuthorID)
	}
	return entity.Echo{
		Mutable:    entity.NewMutable(id, time.Time{}),
		AuthorID:   author,
		Visibility: entity.Visibility(row.Visibility),
		Status:     entity.EchoStatus(row.Status),
	}, nil
}

// ListPage returns one keyset page ordered by (created_at, id) in the requested
// direction.
func (r *Echoes) ListPage(ctx context.Context, in echo.EchoFilter) (pagination.Page[entity.Echo], error) {
	if in.Limit <= 0 {
		return pagination.Page[entity.Echo]{}, nil
	}
	var (
		rows []sqlcgen.Echo
		err  error
	)
	if in.Status == entity.EchoStatusDraft {
		args := draftPageParams(in)
		args.Limit = int64(in.Limit) + 1
		rows, err = r.q.ListDraftEchoesPage(ctx, args)
	} else {
		args, paramErr := publishedPageParams(in)
		if paramErr != nil {
			return pagination.Page[entity.Echo]{}, paramErr
		}
		args.Limit = int64(in.Limit) + 1
		if in.Desc {
			rows, err = r.q.ListPublishedEchoesPageDesc(ctx, sqlcgen.ListPublishedEchoesPageDescParams(args))
		} else {
			rows, err = r.q.ListPublishedEchoesPageAsc(ctx, args)
		}
	}
	if err != nil {
		return pagination.Page[entity.Echo]{}, wrap(err)
	}
	echoes := make([]entity.Echo, 0, len(rows))
	for _, row := range rows {
		e, err := echoFromRow(row)
		if err != nil {
			return pagination.Page[entity.Echo]{}, err
		}
		echoes = append(echoes, e)
	}
	if err := r.loadLinks(ctx, echoes); err != nil {
		return pagination.Page[entity.Echo]{}, err
	}
	key := func(e entity.Echo) pagination.Key {
		return pagination.Key{Sort: e.PublishedAt.UnixMilli(), ID: e.ID.String()}
	}
	if in.Status == entity.EchoStatusDraft {
		key = func(e entity.Echo) pagination.Key {
			return pagination.Key{Sort: e.UpdatedAt.UnixMilli(), ID: e.ID.String()}
		}
	}
	return pagination.NewPage(echoes, in.Limit, key), nil
}

// GetRandom returns one readable Echo, or entity.ErrNotFound for an empty timeline.
func (r *Echoes) GetRandom(ctx context.Context, in echo.EchoFilter) (entity.Echo, error) {
	row, err := r.q.RandomEcho(ctx, nilableID(in.ViewerID))
	if err != nil {
		return entity.Echo{}, wrap(err)
	}
	e, err := echoFromRow(row)
	if err != nil {
		return entity.Echo{}, err
	}
	echoes := []entity.Echo{e}
	if err := r.loadLinks(ctx, echoes); err != nil {
		return entity.Echo{}, err
	}
	return echoes[0], nil
}

// ListPublicRefs returns lightweight references to public Echoes, newest
// update first.
func (r *Echoes) ListPublicRefs(ctx context.Context, limit, offset int) ([]echo.EchoRef, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := r.q.ListPublicEchoRefs(ctx, sqlcgen.ListPublicEchoRefsParams{
		Limit:  int64(limit),
		Offset: int64(offset),
	})
	if err != nil {
		return nil, wrap(err)
	}
	refs := make([]echo.EchoRef, 0, len(rows))
	for _, row := range rows {
		id, ok := entity.ParseEchoID(row.ID)
		if !ok {
			return nil, fmt.Errorf("repository: bad echo id %q", row.ID)
		}
		refs = append(refs, echo.EchoRef{
			ID:        id,
			Kind:      entity.EchoKind(row.Kind),
			UpdatedAt: time.UnixMilli(row.UpdatedAt).UTC(),
		})
	}
	return refs, nil
}

// GetPublicStats returns how many public Echoes exist and when the newest one
// changed.
func (r *Echoes) GetPublicStats(ctx context.Context) (int, time.Time, error) {
	row, err := r.q.GetPublicEchoStats(ctx)
	if err != nil {
		return 0, time.Time{}, wrap(err)
	}
	var updated time.Time
	if row.UpdatedAt > 0 {
		updated = time.UnixMilli(row.UpdatedAt).UTC()
	}
	return int(row.Count), updated, nil
}

// Update replaces the writable aggregate in one transaction. The version
// check makes concurrent edits fail instead of silently overwriting.
func (r *Echoes) Update(ctx context.Context, e entity.Echo, expected uint64, now time.Time) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		n, err := q.UpdateEcho(ctx, sqlcgen.UpdateEchoParams{
			Title:           e.Title,
			Content:         e.Content,
			Layout:          string(e.Layout),
			Visibility:      string(e.Visibility),
			Now:             now.UnixMilli(),
			ID:              e.ID.String(),
			ExpectedVersion: int64(expected),
		})
		if err != nil {
			return wrap(err)
		}
		if n != 1 {
			return entity.ErrConflict
		}
		old, err := listEchoAttachments(ctx, q, e.ID)
		if err != nil {
			return err
		}
		for _, a := range old {
			if err := releaseEchoOwner(ctx, q, a.FileID, e.ID, now); err != nil {
				return err
			}
		}
		if err := q.DeleteEchoFiles(ctx, e.ID.String()); err != nil {
			return wrap(err)
		}
		if err := q.DeleteEchoTags(ctx, e.ID.String()); err != nil {
			return wrap(err)
		}
		if err := q.DeleteEchoExtensions(ctx, e.ID.String()); err != nil {
			return wrap(err)
		}
		return insertLinks(ctx, q, e)
	})
}

// PutAttachment adds or moves one file and returns the Echo to its next
// version. Positions are renumbered densely; expected=0 skips the check.
func (r *Echoes) PutAttachment(ctx context.Context, id entity.EchoID, fileID entity.FileID, position int, expected uint64, now time.Time) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		version, err := q.GetEchoVersion(ctx, id.String())
		if err != nil {
			return wrap(err)
		}
		if expected != 0 && uint64(version) != expected {
			return entity.ErrConflict
		}
		attachments, err := listEchoAttachments(ctx, q, id)
		if err != nil {
			return err
		}
		next := make([]entity.Attachment, 0, len(attachments)+1)
		for _, a := range attachments {
			if a.FileID != fileID {
				next = append(next, a)
			}
		}
		if position < 0 {
			position = 0
		}
		if position > len(next) {
			position = len(next)
		}
		next = append(next, entity.Attachment{})
		copy(next[position+1:], next[position:])
		next[position] = entity.Attachment{FileID: fileID}
		for i := range next {
			next[i].Position = i
		}
		if err := replaceLinks(ctx, q, id, next); err != nil {
			return err
		}
		if err := claimEchoOwner(ctx, q, fileID, id, now); err != nil {
			return err
		}
		return incrementEcho(ctx, q, id, now)
	})
}

// DeleteAttachment detaches one file, if present, and bumps the Echo version.
// An absent attachment is a successful no-op.
func (r *Echoes) DeleteAttachment(ctx context.Context, id entity.EchoID, fileID entity.FileID, expected uint64, now time.Time) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		version, err := q.GetEchoVersion(ctx, id.String())
		if err != nil {
			return wrap(err)
		}
		if expected != 0 && uint64(version) != expected {
			return entity.ErrConflict
		}
		attachments, err := listEchoAttachments(ctx, q, id)
		if err != nil {
			return err
		}
		next := make([]entity.Attachment, 0, len(attachments))
		found := false
		for _, a := range attachments {
			if a.FileID == fileID {
				found = true
				continue
			}
			a.Position = len(next)
			next = append(next, a)
		}
		if !found {
			return nil
		}
		if err := replaceLinks(ctx, q, id, next); err != nil {
			return err
		}
		if err := releaseEchoOwner(ctx, q, fileID, id, now); err != nil {
			return err
		}
		return incrementEcho(ctx, q, id, now)
	})
}

func (r *Echoes) Delete(ctx context.Context, id entity.EchoID, now time.Time) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		attachments, err := listEchoAttachments(ctx, q, id)
		if err != nil {
			return err
		}
		for _, a := range attachments {
			if err := releaseEchoOwner(ctx, q, a.FileID, id, now); err != nil {
				return err
			}
		}
		n, err := q.DeleteEcho(ctx, id.String())
		if err != nil {
			return wrap(err)
		}
		if n == 0 {
			return entity.ErrNotFound
		}
		return nil
	})
}

func publishedPageParams(in echo.EchoFilter) (sqlcgen.ListPublishedEchoesPageAscParams, error) {
	p := sqlcgen.ListPublishedEchoesPageAscParams{
		Viewer: nilableID(in.ViewerID),
		Limit:  int64(in.Limit),
	}
	if in.Kind != nil {
		v := string(*in.Kind)
		p.Kind = &v
	}
	if in.Visibility != nil {
		v := string(*in.Visibility)
		p.Visibility = &v
	}
	if in.AuthorID != nil {
		v := in.AuthorID.String()
		p.AuthorID = &v
	}
	if in.Search != "" {
		v := in.Search
		p.Search = &v
	}
	tagJSON, err := tagFilterJSON(in.TagIDs)
	if err != nil {
		return p, err
	}
	p.TagJson = tagJSON
	if in.From != nil {
		v := in.From.UnixMilli()
		p.FromTime = &v
	}
	if in.To != nil {
		v := in.To.UnixMilli()
		p.ToTime = &v
	}
	if in.After != nil {
		v := in.After.Sort
		p.AfterPublishedAt = &v
		id := in.After.ID
		p.AfterID = &id
	}
	return p, nil
}

func draftPageParams(in echo.EchoFilter) sqlcgen.ListDraftEchoesPageParams {
	p := sqlcgen.ListDraftEchoesPageParams{Limit: int64(in.Limit)}
	if in.AuthorID != nil {
		p.AuthorID = in.AuthorID.String()
	}
	if in.Search != "" {
		v := in.Search
		p.Search = &v
	}
	// A malformed tag filter cannot be produced by the service; an encoding
	// failure yields no tag restriction rather than an inaccessible page.
	if tagJSON, err := tagFilterJSON(in.TagIDs); err == nil {
		p.TagJson = tagJSON
	}
	if in.From != nil {
		v := in.From.UnixMilli()
		p.FromTime = &v
	}
	if in.To != nil {
		v := in.To.UnixMilli()
		p.ToTime = &v
	}
	if in.After != nil {
		v := in.After.Sort
		p.AfterUpdatedAt = &v
		id := in.After.ID
		p.AfterID = &id
	}
	return p
}

func tagFilterJSON(ids []entity.TagID) (*string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw := make([]string, 0, len(ids))
	for _, id := range ids {
		raw = append(raw, id.String())
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("repository: encode tag filter: %w", err)
	}
	v := string(encoded)
	return &v, nil
}

func listEchoAttachments(ctx context.Context, q *sqlcgen.Queries, id entity.EchoID) ([]entity.Attachment, error) {
	rows, err := q.ListEchoFileLinks(ctx, id.String())
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]entity.Attachment, 0, len(rows))
	for _, row := range rows {
		fileID, ok := entity.ParseFileID(row.FileID)
		if !ok {
			return nil, fmt.Errorf("repository: bad file id %q", row.FileID)
		}
		out = append(out, entity.Attachment{
			FileID:   fileID,
			Position: int(row.Position),
			IsCover:  row.IsCover == 1,
		})
	}
	return out, nil
}

// Publish moves a draft to the published set. It reports whether the
// transition happened; a second call is a successful no-op.
func (r *Echoes) Publish(ctx context.Context, id entity.EchoID, publishedAt, now time.Time) (bool, error) {
	n, err := r.q.PublishEcho(ctx, sqlcgen.PublishEchoParams{
		PublishedAt: new(publishedAt.UnixMilli()),
		Now:         now.UnixMilli(),
		ID:          id.String(),
	})
	if err != nil {
		return false, wrap(err)
	}
	return n == 1, nil
}

// Unpublish moves a published Echo back to draft and clears its publish time.
func (r *Echoes) Unpublish(ctx context.Context, id entity.EchoID, now time.Time) (bool, error) {
	n, err := r.q.UnpublishEcho(ctx, sqlcgen.UnpublishEchoParams{
		Now: now.UnixMilli(),
		ID:  id.String(),
	})
	if err != nil {
		return false, wrap(err)
	}
	return n == 1, nil
}

// SetCover makes one attached file the cover, or clears the cover when fileID
// is nil. The caller has already checked that the file belongs to the Echo.
func (r *Echoes) SetCover(ctx context.Context, id entity.EchoID, fileID *entity.FileID, now time.Time) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		if _, err := q.ClearEchoCover(ctx, id.String()); err != nil {
			return wrap(err)
		}
		if fileID != nil {
			n, err := q.SetEchoCover(ctx, sqlcgen.SetEchoCoverParams{
				EchoID: id.String(),
				FileID: fileID.String(),
			})
			if err != nil {
				return wrap(err)
			}
			if n != 1 {
				return entity.ErrNotFound
			}
		}
		return incrementEcho(ctx, q, id, now)
	})
}

func incrementEcho(ctx context.Context, q *sqlcgen.Queries, id entity.EchoID, now time.Time) error {
	n, err := q.IncrementEchoVersion(ctx, sqlcgen.IncrementEchoVersionParams{
		Now: now.UnixMilli(),
		ID:  id.String(),
	})
	if err != nil {
		return wrap(err)
	}
	if n != 1 {
		return entity.ErrConflict
	}
	return nil
}

func replaceLinks(ctx context.Context, q *sqlcgen.Queries, id entity.EchoID, attachments []entity.Attachment) error {
	if err := q.DeleteEchoFiles(ctx, id.String()); err != nil {
		return wrap(err)
	}
	for position, a := range attachments {
		if err := q.CreateEchoFile(ctx, sqlcgen.CreateEchoFileParams{
			EchoID:   id.String(),
			FileID:   a.FileID.String(),
			Position: int64(position),
			IsCover:  int64(boolValue(a.IsCover)),
		}); err != nil {
			return wrap(err)
		}
	}
	return nil
}

func insertLinks(ctx context.Context, q *sqlcgen.Queries, e entity.Echo) error {
	for _, a := range e.Attachments {
		if err := claimEchoOwner(ctx, q, a.FileID, e.ID, e.UpdatedAt); err != nil {
			return err
		}
		if err := q.CreateEchoFile(ctx, sqlcgen.CreateEchoFileParams{
			EchoID:   e.ID.String(),
			FileID:   a.FileID.String(),
			Position: int64(a.Position),
			IsCover:  int64(boolValue(a.IsCover)),
		}); err != nil {
			return wrap(err)
		}
	}
	for _, id := range e.TagIDs {
		if err := q.CreateEchoTag(ctx, sqlcgen.CreateEchoTagParams{
			EchoID: e.ID.String(),
			TagID:  id.String(),
		}); err != nil {
			return wrap(err)
		}
	}
	if e.Extension != nil {
		payload, err := json.Marshal(e.Extension.Payload)
		if err != nil {
			return fmt.Errorf("repository: encode echo extension: %w", err)
		}
		if err := q.CreateEchoExtension(ctx, sqlcgen.CreateEchoExtensionParams{
			EchoID:        e.ID.String(),
			Type:          string(e.Extension.Type),
			SchemaVersion: int64(e.Extension.SchemaVersion),
			Payload:       string(payload),
			CreatedAt:     e.CreatedAt.UnixMilli(),
			UpdatedAt:     e.UpdatedAt.UnixMilli(),
		}); err != nil {
			return wrap(err)
		}
	}
	return nil
}

func (r *Echoes) loadLinks(ctx context.Context, echoes []entity.Echo) error {
	if len(echoes) == 0 {
		return nil
	}
	ids := make([]string, 0, len(echoes))
	index := make(map[string]int, len(echoes))
	for i := range echoes {
		raw := echoes[i].ID.String()
		ids = append(ids, raw)
		index[raw] = i
	}

	files, err := r.q.ListEchoFiles(ctx, ids)
	if err != nil {
		return wrap(err)
	}
	for _, row := range files {
		i, ok := index[row.EchoID]
		if !ok {
			continue
		}
		id, ok := entity.ParseFileID(row.FileID)
		if !ok {
			return fmt.Errorf("repository: bad file id %q", row.FileID)
		}
		echoes[i].Attachments = append(echoes[i].Attachments, entity.Attachment{
			FileID:   id,
			Position: int(row.Position),
			IsCover:  row.IsCover == 1,
		})
	}

	tags, err := r.q.ListEchoTags(ctx, ids)
	if err != nil {
		return wrap(err)
	}
	for _, row := range tags {
		i, ok := index[row.EchoID]
		if !ok {
			continue
		}
		id, ok := entity.ParseTagID(row.TagID)
		if !ok {
			return fmt.Errorf("repository: bad tag id %q", row.TagID)
		}
		echoes[i].TagIDs = append(echoes[i].TagIDs, id)
	}

	extensions, err := r.q.ListEchoExtensions(ctx, ids)
	if err != nil {
		return wrap(err)
	}
	for _, row := range extensions {
		i, ok := index[row.EchoID]
		if !ok {
			continue
		}
		echoes[i].Extension = &entity.EchoExtension{
			Type:          entity.ExtensionType(row.Type),
			SchemaVersion: int(row.SchemaVersion),
			Payload:       json.RawMessage(row.Payload),
		}
	}
	return nil
}

func echoFromRow(row sqlcgen.Echo) (entity.Echo, error) {
	echoID, ok := entity.ParseEchoID(row.ID)
	if !ok {
		return entity.Echo{}, fmt.Errorf("repository: bad echo id %q", row.ID)
	}
	author, ok := entity.ParseUserID(row.AuthorID)
	if !ok {
		return entity.Echo{}, fmt.Errorf("repository: bad echo author id %q", row.AuthorID)
	}
	var publishedAt *time.Time
	if row.PublishedAt != nil {
		t := time.UnixMilli(*row.PublishedAt).UTC()
		publishedAt = &t
	}
	return entity.Echo{
		Mutable: entity.Mutable[entity.EchoID]{
			Base:      entity.Base[entity.EchoID]{ID: echoID, CreatedAt: time.UnixMilli(row.CreatedAt).UTC()},
			UpdatedAt: time.UnixMilli(row.UpdatedAt).UTC(),
			Version:   uint64(row.Version),
		},
		AuthorID:    author,
		Kind:        entity.EchoKind(row.Kind),
		Title:       row.Title,
		Content:     row.Content,
		Status:      entity.EchoStatus(row.Status),
		PublishedAt: publishedAt,
		Layout:      entity.Layout(row.Layout),
		Visibility:  entity.Visibility(row.Visibility),
	}, nil
}

func boolValue(v bool) int {
	if v {
		return 1
	}
	return 0
}
