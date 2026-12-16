package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
)

// Users is the users table. Authentication state lives in separate
// repositories; this type only reads and writes the profile row.
type Users struct{ kernel }

// Create inserts one profile row. A duplicate username or email is
// entity.ErrDuplicate, never entity.ErrConflict.
func (r *Users) Create(ctx context.Context, u entity.User) error {
	return wrap(r.q.CreateUser(ctx, insertUserParams(u)))
}

// CreateWithIdentity creates the account and its auth identity atomically.
func (r *Users) CreateWithIdentity(ctx context.Context, u entity.User, identity entity.AuthIdentity) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.CreateUser(ctx, insertUserParams(u)); err != nil {
			return wrap(err)
		}
		return wrap(q.CreateAuthIdentity(ctx, sqlcgen.CreateAuthIdentityParams{
			ID:        identity.ID.String(),
			UserID:    identity.UserID.String(),
			Provider:  identity.Provider,
			Subject:   identity.Subject,
			CreatedAt: identity.CreatedAt.UnixMilli(),
		}))
	})
}

// CreateWithPassword creates the account and its password atomically.
func (r *Users) CreateWithPassword(ctx context.Context, u entity.User, hash string, now time.Time) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.CreateUser(ctx, insertUserParams(u)); err != nil {
			return wrap(err)
		}
		return wrap(q.UpsertPassword(ctx, sqlcgen.UpsertPasswordParams{
			UserID:       u.ID.String(),
			PasswordHash: hash,
			UpdatedAt:    now.UnixMilli(),
		}))
	})
}

func (r *Users) Get(ctx context.Context, id entity.UserID) (entity.User, error) {
	return getUser(ctx, r.q, id)
}

func (r *Users) HasIdentity(ctx context.Context, id entity.UserID) (bool, error) {
	count, err := r.q.CountAuthIdentitiesByUser(ctx, id.String())
	if err != nil {
		return false, wrap(err)
	}
	return count > 0, nil
}

// Owner returns the active owner account.
func (r *Users) GetOwner(ctx context.Context) (entity.User, error) {
	row, err := r.q.GetOwner(ctx)
	if err != nil {
		return entity.User{}, wrap(err)
	}
	return userFromRow(row)
}

// GetByIDs returns users in the caller's order. Missing IDs are omitted.
func (r *Users) GetByIDs(ctx context.Context, ids []entity.UserID) ([]entity.User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw := make([]string, 0, len(ids))
	for _, id := range ids {
		raw = append(raw, id.String())
	}
	rows, err := r.q.GetUsersByIDs(ctx, raw)
	if err != nil {
		return nil, wrap(err)
	}
	byID := make(map[entity.UserID]entity.User, len(rows))
	for _, row := range rows {
		user, err := userFromRow(row)
		if err != nil {
			return nil, err
		}
		byID[user.ID] = user
	}
	out := make([]entity.User, 0, len(ids))
	for _, id := range ids {
		if user, ok := byID[id]; ok {
			out = append(out, user)
		}
	}
	return out, nil
}

func (r *Users) LookupByUsername(ctx context.Context, username string) (entity.User, bool, error) {
	row, err := r.q.GetUserByUsername(ctx, username)
	if err != nil {
		err = wrap(err)
		if errors.Is(err, entity.ErrNotFound) {
			return entity.User{}, false, nil
		}
		return entity.User{}, false, err
	}
	user, err := userFromRow(row)
	if err != nil {
		return entity.User{}, false, err
	}
	return user, true, nil
}

func (r *Users) LookupByEmail(ctx context.Context, email string) (entity.User, bool, error) {
	row, err := r.q.GetUserByEmail(ctx, email)
	if err != nil {
		err = wrap(err)
		if errors.Is(err, entity.ErrNotFound) {
			return entity.User{}, false, nil
		}
		return entity.User{}, false, err
	}
	user, err := userFromRow(row)
	if err != nil {
		return entity.User{}, false, err
	}
	return user, true, nil
}

// ListPage returns one keyset page ordered by (created_at DESC, id DESC).
func (r *Users) ListPage(ctx context.Context, after *pagination.Key, limit int) (pagination.Page[entity.User], error) {
	if limit <= 0 {
		return pagination.Page[entity.User]{}, nil
	}
	params := sqlcgen.ListUsersPageParams{Limit: int64(limit) + 1}
	if after != nil {
		params.AfterCreatedAt = &after.Sort
		params.AfterID = &after.ID
	}
	rows, err := r.q.ListUsersPage(ctx, params)
	if err != nil {
		return pagination.Page[entity.User]{}, wrap(err)
	}
	users := make([]entity.User, 0, len(rows))
	for _, row := range rows {
		user, err := userFromRow(row)
		if err != nil {
			return pagination.Page[entity.User]{}, err
		}
		users = append(users, user)
	}
	return pagination.NewPage(users, limit, func(u entity.User) pagination.Key {
		return pagination.Key{Sort: u.CreatedAt.UnixMilli(), ID: u.ID.String()}
	}), nil
}

// ListByRoles returns active users holding any of the given roles. The
// notification router uses it to resolve an "admins" audience.
func (r *Users) ListByRoles(ctx context.Context, roles []entity.UserRole) ([]entity.User, error) {
	if len(roles) == 0 {
		return nil, nil
	}
	raw := make([]string, 0, len(roles))
	for _, role := range roles {
		raw = append(raw, string(role))
	}
	rows, err := r.q.ListUsersByRoles(ctx, raw)
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]entity.User, 0, len(rows))
	for _, row := range rows {
		user, err := userFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, user)
	}
	return out, nil
}

func (r *Users) Count(ctx context.Context) (int, error) {
	n, err := r.q.CountUsers(ctx)
	if err != nil {
		return 0, wrap(err)
	}
	return int(n), nil
}

// UpdateStatus changes the account state and bumps the version. Credential
// revocation remains the caller's responsibility.
func (r *Users) UpdateStatus(ctx context.Context, id entity.UserID, status entity.UserStatus, expected uint64, now time.Time) (entity.User, error) {
	return withTxValue(ctx, r.kernel, func(q *sqlcgen.Queries) (entity.User, error) {
		n, err := q.UpdateUserStatus(ctx, sqlcgen.UpdateUserStatusParams{
			Status:          string(status),
			Now:             now.UnixMilli(),
			ID:              id.String(),
			ExpectedVersion: int64(expected),
		})
		if err != nil {
			return entity.User{}, wrap(err)
		}
		if n == 0 {
			return entity.User{}, entity.ErrConflict
		}
		return getUser(ctx, q, id)
	})
}

func (r *Users) UpdateRole(ctx context.Context, id entity.UserID, role entity.UserRole, expected uint64, now time.Time) (entity.User, error) {
	return withTxValue(ctx, r.kernel, func(q *sqlcgen.Queries) (entity.User, error) {
		n, err := q.UpdateUserRole(ctx, sqlcgen.UpdateUserRoleParams{
			Role:            string(role),
			Now:             now.UnixMilli(),
			ID:              id.String(),
			ExpectedVersion: int64(expected),
		})
		if err != nil {
			return entity.User{}, wrap(err)
		}
		if n == 0 {
			return entity.User{}, entity.ErrConflict
		}
		return getUser(ctx, q, id)
	})
}

func (r *Users) UpdateProfile(ctx context.Context, u entity.User, expected uint64, now time.Time) (entity.User, error) {
	return withTxValue(ctx, r.kernel, func(q *sqlcgen.Queries) (entity.User, error) {
		current, err := getUser(ctx, q, u.ID)
		if err != nil {
			return entity.User{}, err
		}
		n, err := q.UpdateUserProfile(ctx, sqlcgen.UpdateUserProfileParams{
			Username:        u.Username,
			Nickname:        u.Nickname,
			Email:           u.Email,
			AvatarFileID:    avatarValue(u.AvatarFileID),
			Locale:          u.Locale,
			Timezone:        u.Timezone,
			Now:             now.UnixMilli(),
			ID:              u.ID.String(),
			ExpectedVersion: int64(expected),
		})
		if err != nil {
			return entity.User{}, wrap(err)
		}
		if n == 0 {
			return entity.User{}, entity.ErrConflict
		}
		if err := transferAvatar(ctx, q, current.AvatarFileID, u.AvatarFileID, u.ID, now); err != nil {
			return entity.User{}, err
		}
		return getUser(ctx, q, u.ID)
	})
}

// Purge hard-deletes one non-owner account and its content. The order matters:
// the avatar FK and the content RESTRICT FKs must be released before the user
// row can go. Files are tombstoned, not deleted, so the storage sweep still
// removes their bytes.
func (r *Users) Purge(ctx context.Context, id entity.UserID, now, purgeAt time.Time) error {
	raw := id.String()
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.ClearUserAvatar(ctx, raw); err != nil {
			return wrap(err)
		}
		if _, err := q.TombstoneEchoFilesByAuthor(ctx, sqlcgen.TombstoneEchoFilesByAuthorParams{
			DeletingAt: millis(&now),
			PurgeAt:    millis(&purgeAt),
			UpdatedAt:  now.UnixMilli(),
			AuthorID:   raw,
		}); err != nil {
			return wrap(err)
		}
		if _, err := q.TombstoneUserFiles(ctx, sqlcgen.TombstoneUserFilesParams{
			DeletingAt: millis(&now),
			PurgeAt:    millis(&purgeAt),
			UpdatedAt:  now.UnixMilli(),
			UserID:     &raw,
		}); err != nil {
			return wrap(err)
		}
		if _, err := q.DeleteEchoesByAuthor(ctx, raw); err != nil {
			return wrap(err)
		}
		if _, err := q.TombstoneCommentsByAuthor(ctx, sqlcgen.TombstoneCommentsByAuthorParams{
			Now:      now.UnixMilli(),
			AuthorID: &raw,
		}); err != nil {
			return wrap(err)
		}
		n, err := q.DeleteUser(ctx, raw)
		if err != nil {
			return wrap(err)
		}
		if n != 1 {
			return entity.ErrConflict
		}
		return nil
	})
}

// TransferOwner demotes the current owner and promotes the target atomically.
// The unique partial index requires the demotion first.
func (r *Users) TransferOwner(ctx context.Context, from, to entity.UserID, expectedFrom, expectedTo uint64, now time.Time) (entity.User, entity.User, error) {
	type pair struct{ from, to entity.User }
	out, err := withTxValue(ctx, r.kernel, func(q *sqlcgen.Queries) (pair, error) {
		n, err := q.DemoteOwner(ctx, sqlcgen.DemoteOwnerParams{
			Now:             now.UnixMilli(),
			ID:              from.String(),
			ExpectedVersion: int64(expectedFrom),
		})
		if err != nil {
			return pair{}, wrap(err)
		}
		if n != 1 {
			return pair{}, entity.ErrConflict
		}
		n, err = q.PromoteOwner(ctx, sqlcgen.PromoteOwnerParams{
			Now:             now.UnixMilli(),
			ID:              to.String(),
			ExpectedVersion: int64(expectedTo),
		})
		if err != nil {
			return pair{}, wrap(err)
		}
		if n != 1 {
			return pair{}, entity.ErrConflict
		}
		fromUser, err := getUser(ctx, q, from)
		if err != nil {
			return pair{}, err
		}
		toUser, err := getUser(ctx, q, to)
		if err != nil {
			return pair{}, err
		}
		return pair{from: fromUser, to: toUser}, nil
	})
	if err != nil {
		return entity.User{}, entity.User{}, err
	}
	return out.from, out.to, nil
}

// transferAvatar claims the new avatar before releasing the old one, so a
// failed claim cannot leave the profile pointing at an unowned file.
func transferAvatar(ctx context.Context, q *sqlcgen.Queries, old, next *entity.FileID, owner entity.UserID, now time.Time) error {
	if next != nil && (old == nil || *old != *next) {
		if err := claimPublicOwner(ctx, q, *next, entity.FileOwnerAvatar, owner.String(), now); err != nil {
			return err
		}
	}
	if old != nil && (next == nil || *old != *next) {
		if err := releaseAvatarOwner(ctx, q, old.String(), now); err != nil {
			return err
		}
	}
	return nil
}

func insertUserParams(u entity.User) sqlcgen.CreateUserParams {
	return sqlcgen.CreateUserParams{
		ID:           u.ID.String(),
		Username:     u.Username,
		Nickname:     u.Nickname,
		Email:        u.Email,
		Role:         string(u.Role),
		Status:       string(u.Status),
		AvatarFileID: avatarValue(u.AvatarFileID),
		Locale:       u.Locale,
		Timezone:     u.Timezone,
		Version:      int64(u.Version),
		CreatedAt:    u.CreatedAt.UnixMilli(),
		UpdatedAt:    u.UpdatedAt.UnixMilli(),
	}
}

func getUser(ctx context.Context, q *sqlcgen.Queries, id entity.UserID) (entity.User, error) {
	row, err := q.GetUser(ctx, id.String())
	if err != nil {
		return entity.User{}, wrap(err)
	}
	return userFromRow(row)
}

func userFromRow(row sqlcgen.User) (entity.User, error) {
	parsed, ok := entity.ParseUserID(row.ID)
	if !ok {
		return entity.User{}, fmt.Errorf("repository: bad user id %q", row.ID)
	}
	u := entity.User{
		Mutable: entity.Mutable[entity.UserID]{
			Base:      entity.Base[entity.UserID]{ID: parsed, CreatedAt: time.UnixMilli(row.CreatedAt)},
			UpdatedAt: time.UnixMilli(row.UpdatedAt),
			Version:   uint64(row.Version),
		},
		Username: row.Username,
		Nickname: row.Nickname,
		Email:    row.Email,
		Role:     entity.UserRole(row.Role),
		Status:   entity.UserStatus(row.Status),
		Locale:   row.Locale,
		Timezone: row.Timezone,
	}
	if row.AvatarFileID != nil && *row.AvatarFileID != "" {
		fileID, ok := entity.ParseFileID(*row.AvatarFileID)
		if !ok {
			return entity.User{}, fmt.Errorf("repository: bad avatar file id %q", *row.AvatarFileID)
		}
		u.AvatarFileID = &fileID
	}
	return u, nil
}

func avatarValue(id *entity.FileID) *string {
	if id == nil {
		return nil
	}
	v := id.String()
	return &v
}
