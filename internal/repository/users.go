package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
)

// Users is the users table. Authentication state lives in separate
// repositories; this type only reads and writes the profile row.
type Users struct {
	db *sql.DB
}

func NewUsers(db *sql.DB) *Users { return &Users{db: db} }

func (r *Users) Count(ctx context.Context) (int, error) {
	var n int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return 0, wrap(err)
	}
	return n, nil
}

func (r *Users) Create(ctx context.Context, u entity.User) error {
	_, err := r.db.ExecContext(ctx, insertUser, userArgs(u)...)
	return wrap(err)
}

// CreateWithPassword creates the account row and its password hash in one
// transaction. Registration must not leave a passwordless account behind when
// the second write fails.
func (r *Users) CreateWithIdentity(ctx context.Context, u entity.User, identity entity.AuthIdentity) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, insertUser, userArgs(u)...); err != nil {
		return wrap(err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO auth_identities (id, user_id, provider, subject, created_at)
		VALUES (?, ?, ?, ?, ?)`,
		identity.ID.String(), identity.UserID.String(), identity.Provider, identity.Subject,
		identity.CreatedAt.UnixNano(),
	); err != nil {
		return wrap(err)
	}
	return wrap(tx.Commit())
}

func (r *Users) CreateWithPassword(ctx context.Context, u entity.User, hash string, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, insertUser, userArgs(u)...); err != nil {
		return wrap(err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_passwords (user_id, password_hash, updated_at) VALUES (?, ?, ?)`,
		u.ID.String(), hash, now.UnixNano(),
	); err != nil {
		return wrap(err)
	}
	return wrap(tx.Commit())
}

func (r *Users) Get(ctx context.Context, id entity.UserID) (entity.User, error) {
	row := r.db.QueryRowContext(ctx, userSelect+` WHERE id = ?`, id.String())
	return scanUser(row)
}

// Owner returns the active owner account. It is used for operator alerts such
// as comment notifications, which must not go to an arbitrary admin.
func (r *Users) Owner(ctx context.Context) (entity.User, error) {
	row := r.db.QueryRowContext(ctx, userSelect+`
		WHERE role = 'owner' AND status = 'active'
		ORDER BY created_at ASC LIMIT 1`)
	return scanUser(row)
}

// GetMany returns users in no particular order; callers build their own index.
func (r *Users) GetMany(ctx context.Context, ids []entity.UserID) ([]entity.User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id.String())
	}
	rows, err := r.db.QueryContext(ctx,
		userSelect+` WHERE id IN (`+placeholders(len(ids))+`)`, args...)
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	users := make([]entity.User, 0, len(ids))
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, wrap(rows.Err())
}

func (r *Users) GetByUsername(ctx context.Context, username string) (entity.User, error) {
	row := r.db.QueryRowContext(ctx, userSelect+` WHERE lower(username) = lower(?)`, username)
	return scanUser(row)
}

func (r *Users) GetByEmail(ctx context.Context, email string) (entity.User, error) {
	row := r.db.QueryRowContext(ctx, userSelect+` WHERE email <> '' AND lower(email) = lower(?)`, email)
	return scanUser(row)
}

// List returns one keyset page ordered by (created_at DESC, id DESC). The
// caller passes limit+1 so the service can tell whether another page exists.
func (r *Users) List(ctx context.Context, after *pagination.Key, limit int) ([]entity.User, error) {
	if limit <= 0 {
		return nil, nil
	}
	query := userSelect
	args := make([]any, 0, 4)
	if after != nil {
		query += ` WHERE (created_at < ? OR (created_at = ? AND id < ?))`
		args = append(args, after.Sort, after.Sort, after.ID)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	users := make([]entity.User, 0, limit)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, wrap(rows.Err())
}

// UpdateStatus changes the account state and bumps the version. It does not
// revoke credentials; the service does that after this succeeds.
func (r *Users) UpdateStatus(ctx context.Context, id entity.UserID, status entity.UserStatus, expected uint64, now time.Time) (entity.User, error) {
	return r.update(ctx, id, `
		UPDATE users SET status = ?, version = version + 1, updated_at = ?
		WHERE id = ? AND version = ?`,
		string(status), now.UnixNano(), id.String(), int64(expected),
	)
}

func (r *Users) UpdateRole(ctx context.Context, id entity.UserID, role entity.UserRole, expected uint64, now time.Time) (entity.User, error) {
	return r.update(ctx, id, `
		UPDATE users SET role = ?, version = version + 1, updated_at = ?
		WHERE id = ? AND version = ?`,
		string(role), now.UnixNano(), id.String(), int64(expected),
	)
}

func (r *Users) UpdateProfile(ctx context.Context, u entity.User, expected uint64, now time.Time) (entity.User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return entity.User{}, wrap(err)
	}
	defer func() { _ = tx.Rollback() }()

	var oldAvatar sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT avatar_file_id FROM users WHERE id = ?`, u.ID.String()).Scan(&oldAvatar); err != nil {
		return entity.User{}, wrap(err)
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE users SET username = ?, email = ?, avatar_file_id = ?, locale = ?, timezone = ?,
			version = version + 1, updated_at = ?
		WHERE id = ? AND version = ?`,
		u.Username, u.Email, avatarValue(u.AvatarFileID), u.Locale, u.Timezone,
		now.UnixNano(), u.ID.String(), int64(expected),
	)
	if err != nil {
		return entity.User{}, wrap(err)
	}
	if err := requireOne(res); err != nil {
		return entity.User{}, err
	}

	if u.AvatarFileID != nil && (!oldAvatar.Valid || oldAvatar.String != u.AvatarFileID.String()) {
		res, err := tx.ExecContext(ctx, `UPDATE file_owners
			SET owner_kind = 'avatar', owner_id = ?, updated_at = ?
			WHERE file_id = ? AND owner_kind = 'upload'`,
			u.ID.String(), now.UnixNano(), u.AvatarFileID.String())
		if err != nil {
			return entity.User{}, wrap(err)
		}
		if err := requireOne(res); err != nil {
			return entity.User{}, ErrFileOwnerConflict
		}
	}
	if oldAvatar.Valid && (u.AvatarFileID == nil || oldAvatar.String != u.AvatarFileID.String()) {
		if err := releaseAvatarOwner(ctx, tx, oldAvatar.String, now); err != nil {
			return entity.User{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return entity.User{}, wrap(err)
	}
	return r.Get(ctx, u.ID)
}

func releaseAvatarOwner(ctx context.Context, tx *sql.Tx, fileID string, now time.Time) error {
	var next string
	err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE avatar_file_id = ? LIMIT 1`, fileID).Scan(&next)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return wrap(err)
	}
	if next != "" {
		_, err = tx.ExecContext(ctx, `UPDATE file_owners SET owner_kind = 'avatar', owner_id = ?, updated_at = ?
			WHERE file_id = ?`, next, now.UnixNano(), fileID)
		return wrap(err)
	}
	_, err = tx.ExecContext(ctx, `UPDATE file_owners SET owner_kind = 'upload',
		owner_id = COALESCE((SELECT uploader_id FROM files WHERE id = file_owners.file_id), ''), updated_at = ?
		WHERE file_id = ? AND owner_kind = 'avatar'`, now.UnixNano(), fileID)
	return wrap(err)
}

// TransferOwner demotes the current owner and promotes the target in one
// transaction. The unique partial index requires the demotion first. Both
// versions are checked, and a zero-row update aborts the whole transfer.
func (r *Users) TransferOwner(ctx context.Context, from, to entity.UserID, expectedFrom, expectedTo uint64, now time.Time) (entity.User, entity.User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return entity.User{}, entity.User{}, wrap(err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		UPDATE users SET role = 'admin', version = version + 1, updated_at = ?
		WHERE id = ? AND role = 'owner' AND version = ?`,
		now.UnixNano(), from.String(), int64(expectedFrom),
	)
	if err != nil {
		return entity.User{}, entity.User{}, wrap(err)
	}
	if err := requireOne(res); err != nil {
		return entity.User{}, entity.User{}, err
	}

	res, err = tx.ExecContext(ctx, `
		UPDATE users SET role = 'owner', version = version + 1, updated_at = ?
		WHERE id = ? AND role = 'admin' AND version = ?`,
		now.UnixNano(), to.String(), int64(expectedTo),
	)
	if err != nil {
		return entity.User{}, entity.User{}, wrap(err)
	}
	if err := requireOne(res); err != nil {
		return entity.User{}, entity.User{}, err
	}

	fromUser, err := scanUser(tx.QueryRowContext(ctx, userSelect+` WHERE id = ?`, from.String()))
	if err != nil {
		return entity.User{}, entity.User{}, err
	}
	toUser, err := scanUser(tx.QueryRowContext(ctx, userSelect+` WHERE id = ?`, to.String()))
	if err != nil {
		return entity.User{}, entity.User{}, err
	}
	return fromUser, toUser, wrap(tx.Commit())
}

func requireOne(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return wrap(err)
	}
	if n != 1 {
		return ErrConflict
	}
	return nil
}

const userSelect = `SELECT id, username, email, role, status, avatar_file_id, locale, timezone,
	version, created_at, updated_at FROM users`

type scanner interface {
	Scan(dest ...any) error
}

func scanUser(row scanner) (entity.User, error) {
	var (
		id, username, email, role, status, locale, timezone string
		avatar                                              sql.NullString
		version, created, updated                           int64
	)
	if err := row.Scan(&id, &username, &email, &role, &status, &avatar, &locale, &timezone, &version, &created, &updated); err != nil {
		return entity.User{}, wrap(err)
	}
	parsed, ok := entity.ParseUserID(id)
	if !ok {
		return entity.User{}, ErrNotFound
	}
	u := entity.User{
		Mutable: entity.Mutable[entity.UserID]{
			Base:      entity.Base[entity.UserID]{ID: parsed, CreatedAt: time.Unix(0, created)},
			UpdatedAt: time.Unix(0, updated),
			Version:   uint64(version),
		},
		Username: username,
		Email:    email,
		Role:     entity.UserRole(role),
		Status:   entity.UserStatus(status),
		Locale:   locale,
		Timezone: timezone,
	}
	if avatar.Valid && avatar.String != "" {
		fileID, ok := entity.ParseFileID(avatar.String)
		if !ok {
			return entity.User{}, ErrNotFound
		}
		u.AvatarFileID = &fileID
	}
	return u, nil
}

func (r *Users) update(ctx context.Context, id entity.UserID, query string, args ...any) (entity.User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return entity.User{}, wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return entity.User{}, wrap(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return entity.User{}, wrap(err)
	}
	if n == 0 {
		return entity.User{}, ErrConflict
	}
	row := tx.QueryRowContext(ctx, userSelect+` WHERE id = ?`, id.String())
	u, err := scanUser(row)
	if err != nil {
		return entity.User{}, err
	}
	return u, wrap(tx.Commit())
}

const insertUser = `INSERT INTO users (
		id, username, email, role, status, avatar_file_id, locale, timezone,
		version, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

func userArgs(u entity.User) []any {
	return []any{
		u.ID.String(), u.Username, u.Email, string(u.Role), string(u.Status), avatarValue(u.AvatarFileID),
		u.Locale, u.Timezone, int64(u.Version), u.CreatedAt.UnixNano(), u.UpdatedAt.UnixNano(),
	}
}

func avatarValue(id *entity.FileID) *string {
	if id == nil {
		return nil
	}
	v := id.String()
	return &v
}
