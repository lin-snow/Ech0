package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

// Display metadata is one row next to the File and belongs to the same
// aggregate: only this package knows the split, readers see it as a field of
// File. The payload column is opaque here — entity owns its shape — so adding
// a display field never changes this file or the table.
//
// Precedence is directional, not ranked: the server fallback inserts only when
// the row is absent, the uploader's answer always replaces it.

// GetMetadata returns one file's metadata and whether a usable row exists.
func (r *Files) GetMetadata(ctx context.Context, id entity.FileID) (entity.FileMeta, bool, error) {
	row, err := r.q.GetFileMetadata(ctx, id.String())
	if err != nil {
		err = wrap(err)
		if errors.Is(err, entity.ErrNotFound) {
			return entity.FileMeta{}, false, nil
		}
		return entity.FileMeta{}, false, err
	}
	return *metaFromRow(row), true, nil
}

// SetMetadata stores the uploader's answer; it always wins over an earlier row.
func (r *Files) SetMetadata(ctx context.Context, id entity.FileID, meta entity.FileMeta, now time.Time) error {
	return wrap(r.q.UpsertFileMetadata(ctx, sqlcgen.UpsertFileMetadataParams{
		FileID:    id.String(),
		Kind:      string(meta.Kind),
		Payload:   string(meta.Payload),
		UpdatedAt: now.UnixMilli(),
	}))
}

// SetMetadataMany stores several metadata rows atomically, so a pair's two
// halves cannot commit independently.
func (r *Files) SetMetadataMany(ctx context.Context, metas []entity.FileMeta, now time.Time) error {
	if len(metas) == 0 {
		return nil
	}
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		for _, meta := range metas {
			if err := q.UpsertFileMetadata(ctx, sqlcgen.UpsertFileMetadataParams{
				FileID:    meta.FileID.String(),
				Kind:      string(meta.Kind),
				Payload:   string(meta.Payload),
				UpdatedAt: now.UnixMilli(),
			}); err != nil {
				return wrap(err)
			}
		}
		return nil
	})
}

// fillMeta records a server measurement without overwriting an uploader's row.
func fillMeta(ctx context.Context, q *sqlcgen.Queries, id entity.FileID, meta *entity.FileMeta, updatedAt int64) error {
	if meta == nil || len(meta.Payload) == 0 {
		return nil // display metadata never fails an upload
	}
	return wrap(q.InsertFileMetadataIfAbsent(ctx, sqlcgen.InsertFileMetadataIfAbsentParams{
		FileID:    id.String(),
		Kind:      string(meta.Kind),
		Payload:   string(meta.Payload),
		UpdatedAt: updatedAt,
	}))
}

// attachMeta fills Meta for a whole page in one query: metadata is read with
// every list, so it must never cost a query per row.
func attachMeta(ctx context.Context, q *sqlcgen.Queries, files []entity.File) error {
	if len(files) == 0 {
		return nil
	}
	ids := make([]string, 0, len(files))
	for _, file := range files {
		ids = append(ids, file.ID.String())
	}
	rows, err := q.ListFileMetadata(ctx, ids)
	if err != nil {
		return wrap(err)
	}
	byID := make(map[string]*entity.FileMeta, len(rows))
	for _, row := range rows {
		if meta := metaFromRow(row); meta != nil {
			byID[row.FileID] = meta
		}
	}
	for i := range files {
		files[i].Meta = byID[files[i].ID.String()]
	}
	return nil
}

// metaFromRow maps the row field for field.
func metaFromRow(row sqlcgen.FileMetadatum) *entity.FileMeta {
	id, ok := entity.ParseFileID(row.FileID)
	if !ok {
		return nil
	}
	return &entity.FileMeta{
		FileID:    id,
		Kind:      entity.MetaKind(row.Kind),
		Payload:   json.RawMessage(row.Payload),
		UpdatedAt: time.UnixMilli(row.UpdatedAt),
	}
}
