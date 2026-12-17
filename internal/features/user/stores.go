package user

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
)

// UserStore is the persistence surface the user use cases need.
type UserStore interface {
	Get(ctx context.Context, id entity.UserID) (entity.User, error)
	ListPage(ctx context.Context, after *pagination.Key, limit int) (pagination.Page[entity.User], error)
	LookupByUsername(ctx context.Context, username string) (entity.User, bool, error)
	LookupByEmail(ctx context.Context, email string) (entity.User, bool, error)
	UpdateStatus(ctx context.Context, id entity.UserID, status entity.UserStatus, expected uint64, now time.Time) (entity.User, error)
	UpdateRole(ctx context.Context, id entity.UserID, role entity.UserRole, expected uint64, now time.Time) (entity.User, error)
	UpdateProfile(ctx context.Context, u entity.User, expected uint64, now time.Time) (entity.User, error)
	TransferOwner(ctx context.Context, from, to entity.UserID, expectedFrom, expectedTo uint64, now time.Time) (entity.User, entity.User, error)
	Purge(ctx context.Context, id entity.UserID, now, purgeAt time.Time) error
}

// CredentialStore is the credential persistence surface the user use cases need.
type CredentialStore interface {
	RevokeAll(ctx context.Context, userID entity.UserID, except entity.CredentialID, now time.Time) error
}
