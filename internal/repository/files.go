package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
)

// Files is the files table. It knows SQL and entity.File; it knows nothing
// about storage providers, HTTP, or policy.
type Files struct {
	db *sql.DB
	q  *sqlcgen.Queries
}

func NewFiles(db *sql.DB) *Files { return &Files{db: db, q: sqlcgen.New(db)} }

// PurgeItem is one tombstone the sweep may destroy.
type PurgeItem struct {
	ID         entity.FileID
	StorageID  string
	StorageKey string
}

// Insert writes one finalized row. Managed bytes were already written by the
// caller; linked rows carry no byte metadata.
func (r *Files) Insert(ctx context.Context, f entity.File) error {
	if err := f.Validate(); err != nil {
		return err
	}
	var uploader *string
	ownerID := ""
	if f.UploaderID != (entity.UserID{}) {
		v := f.UploaderID.String()
		uploader = &v
		ownerID = v
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.q.WithTx(tx).InsertFile(ctx, sqlcgen.InsertFileParams{
		ID:         f.ID.String(),
		UploaderID: uploader,
		Kind:       string(f.Kind),
		Name:       f.Name,
		MimeType:   f.MIMEType,
		Size:       f.Size,
		Checksum:   f.Checksum,
		StorageID:  f.StorageID,
		StorageKey: f.StorageKey,
		Url:        f.URL,
		Version:    int64(f.Version),
		CreatedAt:  f.CreatedAt.UnixNano(),
		UpdatedAt:  f.UpdatedAt.UnixNano(),
	}); err != nil {
		return wrap(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO file_owners (file_id, owner_kind, owner_id, updated_at)
		VALUES (?, 'upload', ?, ?)`, f.ID.String(), ownerID, f.UpdatedAt.UnixNano()); err != nil {
		return wrap(err)
	}
	return wrap(tx.Commit())
}

// Owner returns the file's single authorization parent.
// ClaimPublicOwner assigns a public profile/system owner to an unbound upload.
func (r *Files) ClaimPublicOwner(ctx context.Context, id entity.FileID, kind entity.FileOwnerKind, ownerID string, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := claimPublicOwner(ctx, tx, id, kind, ownerID, now); err != nil {
		return err
	}
	return wrap(tx.Commit())
}

func (r *Files) Owner(ctx context.Context, id entity.FileID) (entity.FileOwner, error) {
	var owner entity.FileOwner
	var fileID, kind, ownerID string
	var updatedAt int64
	err := r.db.QueryRowContext(ctx, `SELECT file_id, owner_kind, owner_id, updated_at
		FROM file_owners WHERE file_id = ?`, id.String()).Scan(&fileID, &kind, &ownerID, &updatedAt)
	if err != nil {
		return entity.FileOwner{}, wrap(err)
	}
	parsed, ok := entity.ParseFileID(fileID)
	if !ok {
		return entity.FileOwner{}, fmt.Errorf("repository: bad file id %q", fileID)
	}
	owner.FileID = parsed
	owner.Kind = entity.FileOwnerKind(kind)
	owner.OwnerID = ownerID
	owner.UpdatedAt = time.Unix(0, updatedAt).UTC()
	return owner, nil
}

func (r *Files) Get(ctx context.Context, id entity.FileID) (entity.File, error) {
	row, err := r.q.GetFile(ctx, id.String())
	if err != nil {
		return entity.File{}, wrap(err)
	}
	return fileFromRow(row)
}

// GetMany returns files in no particular order; callers build their own index.
func (r *Files) GetMany(ctx context.Context, ids []entity.FileID) ([]entity.File, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id.String())
	}
	rows, err := r.db.QueryContext(ctx, fileSelect+` WHERE id IN (`+placeholders(len(ids))+`)`, args...)
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	files := make([]entity.File, 0, len(ids))
	for rows.Next() {
		var row sqlcgen.File
		if err := rows.Scan(
			&row.ID, &row.UploaderID, &row.Kind, &row.Name, &row.MimeType, &row.Size, &row.Checksum,
			&row.StorageID, &row.StorageKey, &row.Url, &row.DeletingAt,
			&row.PurgeAt, &row.GcLeaseUntil, &row.Version, &row.CreatedAt, &row.UpdatedAt,
		); err != nil {
			return nil, wrap(err)
		}
		file, err := fileFromRow(row)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, wrap(rows.Err())
}

const fileSelect = `SELECT id, uploader_id, kind, name, mime_type, size, checksum,
	storage_id, storage_key, url, deleting_at, purge_at, gc_lease_until,
	version, created_at, updated_at FROM files`

func (r *Files) Rename(ctx context.Context, id entity.FileID, name string, now time.Time) (entity.File, error) {
	return r.mutate(ctx, func(q *sqlcgen.Queries) (int64, error) {
		return q.RenameFile(ctx, sqlcgen.RenameFileParams{
			Name:      name,
			UpdatedAt: now.UnixNano(),
			ID:        id.String(),
		})
	}, id, ErrNotFound)
}

// Tombstone marks the row deleted and schedules it for the sweep. The storage
// key stays behind: the bytes are still there.
func (r *Files) Tombstone(ctx context.Context, id entity.FileID, now, purgeAt time.Time) (entity.File, error) {
	return r.mutate(ctx, func(q *sqlcgen.Queries) (int64, error) {
		return q.TombstoneFile(ctx, sqlcgen.TombstoneFileParams{
			DeletingAt: nanos(&now),
			PurgeAt:    nanos(&purgeAt),
			UpdatedAt:  now.UnixNano(),
			ID:         id.String(),
		})
	}, id, ErrNotFound)
}

// mutate runs one conditional update and returns the fresh row. n == 0 means
// the guard failed; missing is the caller's chosen error.
func (r *Files) mutate(ctx context.Context, exec func(*sqlcgen.Queries) (int64, error), id entity.FileID, missing error) (entity.File, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return entity.File{}, err
	}
	defer func() { _ = tx.Rollback() }()

	q := r.q.WithTx(tx)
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
	if err := tx.Commit(); err != nil {
		return entity.File{}, err
	}
	return fileFromRow(row)
}

// ClaimPurge selects due tombstones and leases them for deletion. Two sweeps
// can select the same row, but DeleteFile removes it only under the exact lease
// value; object deletion is idempotent. A crash only delays the row until the
// lease expires.
func (r *Files) ClaimPurge(ctx context.Context, now, leaseUntil time.Time, limit int) ([]PurgeItem, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	q := r.q.WithTx(tx)
	due := now.UnixNano()
	lease := leaseUntil.UnixNano()
	rows, err := q.ListPurgeCandidates(ctx, sqlcgen.ListPurgeCandidatesParams{
		Due:      &due,
		PageSize: int64(limit),
	})
	if err != nil {
		return nil, err
	}

	items := make([]PurgeItem, 0, len(rows))
	for _, row := range rows {
		n, err := q.LeaseFile(ctx, sqlcgen.LeaseFileParams{
			GcLeaseUntil: &lease,
			ID:           row.ID,
		})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			continue // someone else purged it between select and lease
		}
		id, err := uuid.Parse(row.ID)
		if err != nil {
			return nil, fmt.Errorf("repository: bad file id %q: %w", row.ID, err)
		}
		items = append(items, PurgeItem{ID: entity.FileID(id), StorageID: row.StorageID, StorageKey: row.StorageKey})
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return items, nil
}

// Purge removes one leased tombstone. A row that is no longer leased under
// this value is left alone: the sweep that owns it will finish.
func (r *Files) Purge(ctx context.Context, id entity.FileID, leaseUntil time.Time) error {
	lease := leaseUntil.UnixNano()
	_, err := r.q.DeleteFile(ctx, sqlcgen.DeleteFileParams{
		ID:           id.String(),
		GcLeaseUntil: &lease,
	})
	return wrap(err)
}

// DeleteNow removes a linked row. There are no bytes and no tombstone: the row
// is the only state to destroy.
func (r *Files) DeleteNow(ctx context.Context, id entity.FileID) error {
	n, err := r.q.DeleteFileNow(ctx, id.String())
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func fileFromRow(row sqlcgen.File) (entity.File, error) {
	rawID, err := uuid.Parse(row.ID)
	if err != nil {
		return entity.File{}, fmt.Errorf("repository: bad file id %q: %w", row.ID, err)
	}
	f := entity.NewFile(entity.FileID(rawID), time.Unix(0, row.CreatedAt).UTC())
	f.Version = uint64(row.Version)
	f.UpdatedAt = time.Unix(0, row.UpdatedAt).UTC()
	f.Name = row.Name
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

func wrap(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case strings.Contains(err.Error(), "UNIQUE constraint failed"):
		return fmt.Errorf("%w: %w", ErrConflict, err)
	default:
		return err
	}
}

func nanos(t *time.Time) *int64 {
	if t == nil {
		return nil
	}
	v := t.UnixNano()
	return &v
}

func timeOf(v *int64) *time.Time {
	if v == nil {
		return nil
	}
	t := time.Unix(0, *v).UTC()
	return &t
}

// FileList is one page query for the file browser. ViewerID and All are
// already resolved by the service.
type FileList struct {
	ViewerID   *entity.UserID
	All        bool
	Status     *entity.FileStatus
	StorageID  *string
	UploaderID *entity.UserID
	Search     string
	After      *pagination.Key
	Limit      int
}

func (r *Files) List(ctx context.Context, in FileList) ([]entity.File, error) {
	if in.Limit <= 0 {
		return nil, nil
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

	rows, err := r.q.ListFilesDesc(ctx, sqlcgen.ListFilesDescParams{
		All:        in.All,
		ViewerID:   viewer,
		Status:     status,
		StorageID:  in.StorageID,
		UploaderID: uploader,
		Search:     search,
		AfterSort:  afterSort,
		AfterID:    afterID,
		Limit:      int64(in.Limit),
	})
	if err != nil {
		return nil, wrap(err)
	}
	return fileEntities(rows)
}

func fileEntities(rows []sqlcgen.File) ([]entity.File, error) {
	out := make([]entity.File, 0, len(rows))
	for _, row := range rows {
		file, err := fileFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, file)
	}
	return out, nil
}
