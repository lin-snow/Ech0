package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/echo"
)

// Tags owns the shared label rows. Usage counts are never stored: they are
// counted from echo_tags under the caller's read authority.
type Tags struct{ kernel }

func (r *Tags) Create(ctx context.Context, t entity.Tag) error {
	return wrap(r.q.CreateTag(ctx, sqlcgen.CreateTagParams{
		ID:        t.ID.String(),
		Name:      t.Name,
		Slug:      t.Slug,
		Version:   int64(t.Version),
		CreatedAt: t.CreatedAt.UnixMilli(),
		UpdatedAt: t.UpdatedAt.UnixMilli(),
	}))
}

func (r *Tags) Get(ctx context.Context, id entity.TagID) (entity.Tag, error) {
	row, err := r.q.GetTag(ctx, id.String())
	if err != nil {
		return entity.Tag{}, wrap(err)
	}
	return tagFromRow(row)
}

func (r *Tags) GetByName(ctx context.Context, name string) (entity.Tag, error) {
	row, err := r.q.GetTagByName(ctx, name)
	if err != nil {
		return entity.Tag{}, wrap(err)
	}
	return tagFromRow(row)
}

// GetByIDs returns tags in the caller's order. Missing IDs are omitted.
func (r *Tags) GetByIDs(ctx context.Context, ids []entity.TagID) ([]entity.Tag, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw := make([]string, 0, len(ids))
	for _, id := range ids {
		raw = append(raw, id.String())
	}
	rows, err := r.q.GetTagsByIDs(ctx, raw)
	if err != nil {
		return nil, wrap(err)
	}
	byID := make(map[entity.TagID]entity.Tag, len(rows))
	for _, row := range rows {
		tag, err := tagFromRow(row)
		if err != nil {
			return nil, err
		}
		byID[tag.ID] = tag
	}
	out := make([]entity.Tag, 0, len(ids))
	for _, id := range ids {
		if tag, ok := byID[id]; ok {
			out = append(out, tag)
		}
	}
	return out, nil
}

func (r *Tags) List(ctx context.Context, viewer *entity.UserID) ([]echo.TagUsage, error) {
	rows, err := r.q.ListTags(ctx, nilableID(viewer))
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]echo.TagUsage, 0, len(rows))
	for _, row := range rows {
		tag, err := tagFromRow(sqlcgen.Tag{
			ID: row.ID, Name: row.Name, Slug: row.Slug, Version: row.Version,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, echo.TagUsage{Tag: tag, Count: int(row.UsageCount)})
	}
	return out, nil
}

// UsageCounts returns visible counts for every tag, keyed by id.
func (r *Tags) UsageCounts(ctx context.Context, viewer *entity.UserID) (map[entity.TagID]int, error) {
	rows, err := r.q.ListTagUsage(ctx, nilableID(viewer))
	if err != nil {
		return nil, wrap(err)
	}
	out := make(map[entity.TagID]int, len(rows))
	for _, row := range rows {
		id, ok := entity.ParseTagID(row.ID)
		if !ok {
			return nil, fmt.Errorf("repository: bad tag id %q", row.ID)
		}
		out[id] = int(row.UsageCount)
	}
	return out, nil
}

func (r *Tags) Delete(ctx context.Context, id entity.TagID) error {
	n, err := r.q.DeleteTag(ctx, id.String())
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func tagFromRow(row sqlcgen.Tag) (entity.Tag, error) {
	tagID, ok := entity.ParseTagID(row.ID)
	if !ok {
		return entity.Tag{}, fmt.Errorf("repository: bad tag id %q", row.ID)
	}
	return entity.Tag{
		Mutable: entity.Mutable[entity.TagID]{
			Base:      entity.Base[entity.TagID]{ID: tagID, CreatedAt: time.UnixMilli(row.CreatedAt).UTC()},
			UpdatedAt: time.UnixMilli(row.UpdatedAt).UTC(),
			Version:   uint64(row.Version),
		},
		Name: row.Name,
		Slug: row.Slug,
	}, nil
}

// nilableID converts a viewer to the nullable text parameter used by the
// visibility predicates.
func nilableID(id *entity.UserID) *string {
	if id == nil {
		return nil
	}
	v := id.String()
	return &v
}
