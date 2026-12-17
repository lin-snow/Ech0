package repository

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/file"
	"github.com/lin-snow/ech0/internal/pagination"
)

// Files is the files table. It knows SQL and entity.File; it knows nothing
// about storage providers, HTTP, or policy.
type Files struct{ kernel }

func (r *Files) Create(ctx context.Context, f entity.File) error {
	return r.CreateWithMetadata(ctx, f, nil)
}

// CreateWithMetadata writes the row and its display metadata atomically.
// Metadata never fails the write: a value the entity refuses simply yields no
// metadata row, so an upload cannot be lost to a bad dimension.
func (r *Files) CreateWithMetadata(ctx context.Context, f entity.File, meta *entity.FileMeta) error {
	if err := f.Validate(); err != nil {
		return err
	}
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		if err := insertFile(ctx, q, f); err != nil {
			return err
		}
		return fillMeta(ctx, q, f.ID, meta, f.UpdatedAt.UnixMilli())
	})
}

// Get returns one file with its metadata.
func (r *Files) Get(ctx context.Context, id entity.FileID) (entity.File, error) {
	row, err := r.q.GetFile(ctx, id.String())
	if err != nil {
		return entity.File{}, wrap(err)
	}
	return fileWithMeta(ctx, r.q, row)
}

// GetOwner returns the owner binding. A missing file is entity.ErrNotFound.
func (r *Files) GetOwner(ctx context.Context, id entity.FileID) (entity.FileOwner, error) {
	row, err := r.q.GetFileOwner(ctx, id.String())
	if err != nil {
		return entity.FileOwner{}, wrap(err)
	}
	return entity.FileOwner{
		FileID:  id,
		Kind:    entity.FileOwnerKind(row.OwnerKind),
		OwnerID: row.OwnerID,
		Since:   time.UnixMilli(row.OwnerSince).UTC(),
	}, nil
}

// GetState returns the owner binding and deletion state without the display
// row or metadata. The display cache may be stale; this read is not.
func (r *Files) GetState(ctx context.Context, id entity.FileID) (file.FileState, error) {
	row, err := r.q.GetFileState(ctx, id.String())
	if err != nil {
		return file.FileState{}, wrap(err)
	}
	return file.FileState{
		Owner: entity.FileOwner{
			FileID:  id,
			Kind:    entity.FileOwnerKind(row.OwnerKind),
			OwnerID: row.OwnerID,
			Since:   time.UnixMilli(row.OwnerSince).UTC(),
		},
		DeletingAt: timeOf(row.DeletingAt),
	}, nil
}

// GetByIDs returns files in the caller's order. Missing IDs are omitted.
func (r *Files) GetByIDs(ctx context.Context, ids []entity.FileID) ([]entity.File, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw := make([]string, 0, len(ids))
	for _, id := range ids {
		raw = append(raw, id.String())
	}
	rows, err := r.q.GetFilesByIDs(ctx, raw)
	if err != nil {
		return nil, wrap(err)
	}
	files, err := fileEntities(ctx, r.q, rows)
	if err != nil {
		return nil, err
	}
	byID := make(map[entity.FileID]entity.File, len(files))
	for _, file := range files {
		byID[file.ID] = file
	}
	out := make([]entity.File, 0, len(ids))
	for _, id := range ids {
		if file, ok := byID[id]; ok {
			out = append(out, file)
		}
	}
	return out, nil
}

// ListPage returns one keyset page ordered by (created_at DESC, id DESC).
func (r *Files) ListPage(ctx context.Context, in file.FileList) (pagination.Page[entity.File], error) {
	if in.Limit <= 0 {
		return pagination.Page[entity.File]{}, nil
	}
	var viewer *string
	if in.ViewerID != nil {
		text := in.ViewerID.String()
		viewer = &text
	}
	var status *string
	if in.Status != nil {
		text := string(*in.Status)
		status = &text
	}
	var search *string
	if in.Search != "" {
		search = &in.Search
	}
	var uploader *string
	if in.UploaderID != nil {
		text := in.UploaderID.String()
		uploader = &text
	}
	var afterSort *int64
	var afterID *string
	if in.After != nil {
		afterSort = &in.After.Sort
		text := in.After.ID
		afterID = &text
	}

	rows, err := r.q.ListFilesPage(ctx, sqlcgen.ListFilesPageParams{
		All:        in.All,
		ViewerID:   viewer,
		Status:     status,
		StorageID:  in.StorageID,
		UploaderID: uploader,
		Search:     search,
		AfterSort:  afterSort,
		AfterID:    afterID,
		Limit:      int64(in.Limit) + 1,
	})
	if err != nil {
		return pagination.Page[entity.File]{}, wrap(err)
	}
	files, err := fileEntities(ctx, r.q, rows)
	if err != nil {
		return pagination.Page[entity.File]{}, err
	}
	return pagination.NewPage(files, in.Limit, func(f entity.File) pagination.Key {
		return pagination.Key{Sort: f.CreatedAt.UnixMilli(), ID: f.ID.String()}
	}), nil
}

// ClaimPublicOwner assigns a public profile/system owner to an unbound upload.
func (r *Files) ClaimPublicOwner(ctx context.Context, id entity.FileID, kind entity.FileOwnerKind, ownerID string, now time.Time) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		return claimPublicOwner(ctx, q, id, kind, ownerID, now)
	})
}

// UpdateName changes the display name.
func (r *Files) UpdateName(ctx context.Context, id entity.FileID, name string, now time.Time) (entity.File, error) {
	return r.mutate(ctx, func(q *sqlcgen.Queries) (int64, error) {
		return q.UpdateFileName(ctx, sqlcgen.UpdateFileNameParams{
			Name:      name,
			UpdatedAt: now.UnixMilli(),
			ID:        id.String(),
		})
	}, id, entity.ErrNotFound)
}

// UpdateAlt changes the description assistive technology announces.
func (r *Files) UpdateAlt(ctx context.Context, id entity.FileID, alt string, now time.Time) (entity.File, error) {
	return r.mutate(ctx, func(q *sqlcgen.Queries) (int64, error) {
		return q.UpdateFileAlt(ctx, sqlcgen.UpdateFileAltParams{
			Alt:       alt,
			UpdatedAt: now.UnixMilli(),
			ID:        id.String(),
		})
	}, id, entity.ErrNotFound)
}

// Tombstone marks the row deleted and schedules it for the sweep. The storage
// key stays behind: the bytes are still there. Only an unbound upload may be
// tombstoned; an in-use file is entity.ErrConflict.
func (r *Files) Tombstone(ctx context.Context, id entity.FileID, now, purgeAt time.Time) (entity.File, error) {
	return withTxValue(ctx, r.kernel, func(q *sqlcgen.Queries) (entity.File, error) {
		n, err := q.TombstoneFile(ctx, sqlcgen.TombstoneFileParams{
			DeletingAt: millis(&now),
			PurgeAt:    millis(&purgeAt),
			UpdatedAt:  now.UnixMilli(),
			ID:         id.String(),
		})
		if err != nil {
			return entity.File{}, wrap(err)
		}
		if n == 0 {
			return entity.File{}, guardMiss(ctx, q, id)
		}
		row, err := q.GetFile(ctx, id.String())
		if err != nil {
			return entity.File{}, wrap(err)
		}
		return fileFromRow(row)
	})
}

// TombstoneOrphans marks every file that no echo, avatar, or instance logo
// references and whose owner binding has been stale since before the cutoff.
func (r *Files) TombstoneOrphans(ctx context.Context, orphanedBefore, now, purgeAt time.Time) (int64, error) {
	n, err := r.q.TombstoneOrphanFiles(ctx, sqlcgen.TombstoneOrphanFilesParams{
		DeletingAt:     millis(&now),
		PurgeAt:        millis(&purgeAt),
		UpdatedAt:      now.UnixMilli(),
		OrphanedBefore: orphanedBefore.UnixMilli(),
	})
	if err != nil {
		return 0, wrap(err)
	}
	return n, nil
}

// ClaimPurge selects due tombstones and leases them for deletion. Two sweeps
// can select the same row, but DeleteFile removes it only under the exact lease
// value; object deletion is idempotent.
func (r *Files) ClaimPurge(ctx context.Context, now, leaseUntil time.Time, limit int) ([]file.PurgeItem, error) {
	if limit <= 0 {
		return nil, nil
	}
	return withTxValue(ctx, r.kernel, func(q *sqlcgen.Queries) ([]file.PurgeItem, error) {
		due := now.UnixMilli()
		lease := leaseUntil.UnixMilli()
		rows, err := q.ListPurgeCandidates(ctx, sqlcgen.ListPurgeCandidatesParams{
			Due:      &due,
			PageSize: int64(limit),
		})
		if err != nil {
			return nil, wrap(err)
		}

		items := make([]file.PurgeItem, 0, len(rows))
		for _, row := range rows {
			n, err := q.LeaseFile(ctx, sqlcgen.LeaseFileParams{
				GcLeaseUntil: &lease,
				ID:           row.ID,
			})
			if err != nil {
				return nil, wrap(err)
			}
			if n == 0 {
				continue // someone else purged it between select and lease
			}
			id, err := uuid.Parse(row.ID)
			if err != nil {
				return nil, fmt.Errorf("repository: bad file id %q: %w", row.ID, err)
			}
			items = append(items, file.PurgeItem{ID: entity.FileID(id), StorageID: row.StorageID, StorageKey: row.StorageKey})
		}
		return items, nil
	})
}

// Purge removes one leased tombstone. A row no longer leased under this value
// is a no-op: the sweep that owns it will finish.
func (r *Files) Purge(ctx context.Context, id entity.FileID, leaseUntil time.Time) error {
	lease := leaseUntil.UnixMilli()
	_, err := r.q.DeleteFile(ctx, sqlcgen.DeleteFileParams{
		ID:           id.String(),
		GcLeaseUntil: &lease,
	})
	return wrap(err)
}

// DeleteNow removes a linked row. There are no bytes and no tombstone: the row
// is the only state to destroy. The SQL guard keeps an in-use file from being
// deleted underneath its parent.
func (r *Files) DeleteNow(ctx context.Context, id entity.FileID) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		n, err := q.DeleteFileNow(ctx, id.String())
		if err != nil {
			return wrap(err)
		}
		if n == 0 {
			return guardMiss(ctx, q, id)
		}
		return nil
	})
}

func insertFile(ctx context.Context, q *sqlcgen.Queries, f entity.File) error {
	var uploader *string
	ownerID := ""
	if f.UploaderID != (entity.UserID{}) {
		v := f.UploaderID.String()
		uploader = &v
		ownerID = v
	}
	err := q.CreateFile(ctx, sqlcgen.CreateFileParams{
		ID:         f.ID.String(),
		UploaderID: uploader,
		OwnerKind:  string(entity.FileOwnerUpload),
		OwnerID:    ownerID,
		OwnerSince: f.UpdatedAt.UnixMilli(),
		Kind:       string(f.Kind),
		Name:       f.Name,
		Alt:        f.Alt,
		MimeType:   f.MIMEType,
		Size:       f.Size,
		Checksum:   f.Checksum,
		StorageID:  f.StorageID,
		StorageKey: f.StorageKey,
		Url:        f.URL,
		Version:    int64(f.Version),
		CreatedAt:  f.CreatedAt.UnixMilli(),
		UpdatedAt:  f.UpdatedAt.UnixMilli(),
	})
	return wrap(err)
}

// guardMiss distinguishes a missing row from one whose state or ownership
// guard rejected the write.
func guardMiss(ctx context.Context, q *sqlcgen.Queries, id entity.FileID) error {
	if _, err := q.GetFile(ctx, id.String()); err != nil {
		return wrap(err)
	}
	return entity.ErrConflict
}

// mutate runs one conditional update and returns the fresh row. n == 0 means
// the guard failed; missing is the caller's chosen error.
func (r *Files) mutate(ctx context.Context, exec func(*sqlcgen.Queries) (int64, error), id entity.FileID, missing error) (entity.File, error) {
	return withTxValue(ctx, r.kernel, func(q *sqlcgen.Queries) (entity.File, error) {
		n, err := exec(q)
		if err != nil {
			return entity.File{}, wrap(err)
		}
		if n == 0 {
			return entity.File{}, missing
		}
		row, err := q.GetFile(ctx, id.String())
		if err != nil {
			return entity.File{}, wrap(err)
		}
		return fileWithMeta(ctx, q, row)
	})
}

func fileFromRow(row sqlcgen.File) (entity.File, error) {
	rawID, err := uuid.Parse(row.ID)
	if err != nil {
		return entity.File{}, fmt.Errorf("repository: bad file id %q: %w", row.ID, err)
	}
	f := entity.NewFile(entity.FileID(rawID), time.UnixMilli(row.CreatedAt).UTC())
	f.Owner = entity.FileOwner{
		FileID:  entity.FileID(rawID),
		Kind:    entity.FileOwnerKind(row.OwnerKind),
		OwnerID: row.OwnerID,
		Since:   time.UnixMilli(row.OwnerSince).UTC(),
	}
	f.Version = uint64(row.Version)
	f.UpdatedAt = time.UnixMilli(row.UpdatedAt).UTC()
	f.Name = row.Name
	f.Alt = row.Alt
	f.Kind = entity.FileKind(row.Kind)
	f.MIMEType = row.MimeType
	f.Size = row.Size
	f.Checksum = row.Checksum
	f.StorageID = row.StorageID
	f.StorageKey = row.StorageKey
	f.URL = row.Url
	f.DeletingAt = timeOf(row.DeletingAt)
	f.PurgeAt = timeOf(row.PurgeAt)
	f.GCLeaseUntil = timeOf(row.GcLeaseUntil)
	if row.UploaderID != nil {
		rawUploader, err := uuid.Parse(*row.UploaderID)
		if err != nil {
			return entity.File{}, fmt.Errorf("repository: bad uploader id %q: %w", *row.UploaderID, err)
		}
		f.UploaderID = entity.UserID(rawUploader)
	}
	return f, nil
}

func millis(t *time.Time) *int64 {
	if t == nil {
		return nil
	}
	v := t.UnixMilli()
	return &v
}

func timeOf(v *int64) *time.Time {
	if v == nil {
		return nil
	}
	t := time.UnixMilli(*v).UTC()
	return &t
}

// fileEntities builds a page and attaches its metadata in one extra
func fileEntities(ctx context.Context, q *sqlcgen.Queries, rows []sqlcgen.File) ([]entity.File, error) {
	out := make([]entity.File, 0, len(rows))
	for _, row := range rows {
		file, err := fileFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, file)
	}
	if err := attachMeta(ctx, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

func fileWithMeta(ctx context.Context, q *sqlcgen.Queries, row sqlcgen.File) (entity.File, error) {
	files, err := fileEntities(ctx, q, []sqlcgen.File{row})
	if err != nil {
		return entity.File{}, err
	}
	return files[0], nil
}

func milliPtr(t time.Time) *int64 {
	v := t.UnixMilli()
	return &v
}
