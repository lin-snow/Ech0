package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

// ErrFileOwnerConflict means the file already belongs to a different owner.
var ErrFileOwnerConflict = errors.New("repository: file already has an owner")

// claimEchoOwner moves an unbound upload (or the same Echo's attachment) under
// the Echo. A file already owned by another Echo, avatar, or system asset is
// rejected so ownership never silently changes.
func claimEchoOwner(ctx context.Context, tx *sql.Tx, fileID entity.FileID, echoID entity.EchoID, now time.Time) error {
	res, err := tx.ExecContext(ctx, `UPDATE file_owners
		SET owner_kind = 'echo', owner_id = ?, updated_at = ?
		WHERE file_id = ?
		  AND (owner_kind = 'upload' OR (owner_kind = 'echo' AND owner_id = ?))`,
		echoID.String(), now.UnixNano(), fileID.String(), echoID.String())
	if err != nil {
		return wrap(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return ErrFileOwnerConflict
	}
	return nil
}

// releaseEchoOwner returns an attachment to its uploader's unbound pool.
func releaseEchoOwner(ctx context.Context, tx *sql.Tx, fileID entity.FileID, echoID entity.EchoID, now time.Time) error {
	_, err := tx.ExecContext(ctx, `UPDATE file_owners
		SET owner_kind = 'upload',
		    owner_id = COALESCE((SELECT uploader_id FROM files WHERE id = file_owners.file_id), ''),
		    updated_at = ?
		WHERE file_id = ? AND owner_kind = 'echo' AND owner_id = ?`,
		now.UnixNano(), fileID.String(), echoID.String())
	return wrap(err)
}

// claimPublicOwner assigns a profile/system asset. It only takes an unbound
// upload, never an Echo attachment.
func claimPublicOwner(ctx context.Context, tx *sql.Tx, fileID entity.FileID, kind entity.FileOwnerKind, ownerID string, now time.Time) error {
	res, err := tx.ExecContext(ctx, `UPDATE file_owners
		SET owner_kind = ?, owner_id = ?, updated_at = ?
		WHERE file_id = ? AND owner_kind = 'upload'`, kind, ownerID, now.UnixNano(), fileID.String())
	if err != nil {
		return wrap(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return ErrFileOwnerConflict
	}
	return nil
}
