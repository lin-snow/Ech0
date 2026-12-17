package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

// This file is the only writer of files.owner_kind, owner_id, and
// owner_since. Files, Echoes, and Users call these helpers with their
// transaction-bound queries; no other statement may touch the owner columns.

// claimEchoOwner moves an unbound upload (or the same Echo's attachment) under
// the Echo. A file already owned by another Echo, avatar, or system asset is
// rejected so ownership never silently changes.
func claimEchoOwner(ctx context.Context, q *sqlcgen.Queries, fileID entity.FileID, echoID entity.EchoID, now time.Time) error {
	n, err := q.ClaimEchoOwner(ctx, sqlcgen.ClaimEchoOwnerParams{
		EchoID: echoID.String(),
		Now:    now.UnixMilli(),
		ID:     fileID.String(),
	})
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return entity.ErrFileOwnerConflict
	}
	return nil
}

// releaseEchoOwner returns an attachment to its uploader's unbound pool.
func releaseEchoOwner(ctx context.Context, q *sqlcgen.Queries, fileID entity.FileID, echoID entity.EchoID, now time.Time) error {
	_, err := q.ReleaseEchoOwner(ctx, sqlcgen.ReleaseEchoOwnerParams{
		Now:    now.UnixMilli(),
		ID:     fileID.String(),
		EchoID: echoID.String(),
	})
	return wrap(err)
}

// claimPublicOwner binds an unbound upload to an avatar or a system asset. A
// system slot holds one file at a time, so claiming a new one releases the
// previous holder back to its uploader in the same transaction.
func claimPublicOwner(ctx context.Context, q *sqlcgen.Queries, fileID entity.FileID, kind entity.FileOwnerKind, ownerID string, now time.Time) error {
	if kind == entity.FileOwnerSystem {
		if err := q.ReleaseSystemOwners(ctx, sqlcgen.ReleaseSystemOwnersParams{
			Now:     now.UnixMilli(),
			OwnerID: ownerID,
			KeepID:  fileID.String(),
		}); err != nil {
			return wrap(err)
		}
	}
	n, err := q.ClaimPublicOwner(ctx, sqlcgen.ClaimPublicOwnerParams{
		Kind:    string(kind),
		OwnerID: ownerID,
		Now:     now.UnixMilli(),
		ID:      fileID.String(),
	})
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return entity.ErrFileOwnerConflict
	}
	return nil
}

// releaseAvatarOwner hands an old avatar to the user that still references it,
// or returns it to the uploader's unbound pool when nobody does.
func releaseAvatarOwner(ctx context.Context, q *sqlcgen.Queries, fileID string, now time.Time) error {
	next, err := q.GetAvatarUser(ctx, &fileID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return wrap(err)
	}
	if err == nil && next != "" {
		_, err = q.AssignAvatarOwner(ctx, sqlcgen.AssignAvatarOwnerParams{
			UserID: next, Now: now.UnixMilli(), ID: fileID,
		})
		return wrap(err)
	}
	_, err = q.ReleaseAvatarOwner(ctx, sqlcgen.ReleaseAvatarOwnerParams{
		Now: now.UnixMilli(), ID: fileID,
	})
	return wrap(err)
}
