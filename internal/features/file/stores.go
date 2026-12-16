package file

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
)

// FileList is one page query for the file browser. ViewerID and All are the
// resolver's decision; Status, StorageID, UploaderID, and Search narrow it.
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

// PurgeItem is one tombstone the sweep may destroy.
type PurgeItem struct {
	ID         entity.FileID
	StorageID  string
	StorageKey string
}

// FileState is the authoritative authorization and lifecycle slice. It is read
// fresh on every request and is never cached.
type FileState struct {
	Owner      entity.FileOwner
	DeletingAt *time.Time
}

// FileStore is the persistence surface the file use cases need.
type FileStore interface {
	Create(ctx context.Context, f entity.File) error
	CreateWithMetadata(ctx context.Context, f entity.File, meta *entity.FileMeta) error
	Get(ctx context.Context, id entity.FileID) (entity.File, error)
	GetState(ctx context.Context, id entity.FileID) (FileState, error)
	ListPage(ctx context.Context, in FileList) (pagination.Page[entity.File], error)
	ClaimPublicOwner(ctx context.Context, id entity.FileID, kind entity.FileOwnerKind, ownerID string, now time.Time) error
	UpdateName(ctx context.Context, id entity.FileID, name string, now time.Time) (entity.File, error)
	UpdateAlt(ctx context.Context, id entity.FileID, alt string, now time.Time) (entity.File, error)
	Tombstone(ctx context.Context, id entity.FileID, now, purgeAt time.Time) (entity.File, error)
	TombstoneOrphans(ctx context.Context, orphanedBefore, now, purgeAt time.Time) (int64, error)
	ClaimPurge(ctx context.Context, now, leaseUntil time.Time, limit int) ([]PurgeItem, error)
	Purge(ctx context.Context, id entity.FileID, leaseUntil time.Time) error
	DeleteNow(ctx context.Context, id entity.FileID) error
	SetMetadata(ctx context.Context, id entity.FileID, meta entity.FileMeta, now time.Time) error
	SetMetadataMany(ctx context.Context, metas []entity.FileMeta, now time.Time) error
}
