package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

type Credentials struct {
	db *sql.DB
}

func NewCredentials(db *sql.DB) *Credentials { return &Credentials{db: db} }

func (r *Credentials) Insert(ctx context.Context, c entity.Credential) error {
	scopes, err := json.Marshal(c.Scopes)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO credentials (
			id, user_id, kind, secret_hash, name, scopes, audience,
			expires_at, revoked_at, last_used_at, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID.String(), c.UserID.String(), string(c.Kind), c.SecretHash, c.Name, string(scopes),
		c.Audience, c.ExpiresAt.UnixNano(), nanos(c.RevokedAt), nanos(c.LastUsedAt),
		c.CreatedAt.UnixNano(), c.UpdatedAt.UnixNano(),
	)
	return wrap(err)
}

func (r *Credentials) Lookup(ctx context.Context, hash []byte, kind entity.CredentialKind) (entity.CredentialRecord, bool, error) {
	record, err := r.Resolve(ctx, hash, kind)
	if errors.Is(err, ErrNotFound) {
		return entity.CredentialRecord{}, false, nil
	}
	if err != nil {
		return entity.CredentialRecord{}, false, err
	}
	return record, true, nil
}

func (r *Credentials) Resolve(ctx context.Context, hash []byte, kind entity.CredentialKind) (entity.CredentialRecord, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT c.id, c.user_id, c.kind, c.secret_hash, c.name, c.scopes, c.audience,
			c.expires_at, c.revoked_at, c.last_used_at, c.created_at, c.updated_at,
			u.role, u.status
		FROM credentials c JOIN users u ON u.id = c.user_id
		WHERE c.secret_hash = ? AND c.kind = ? AND c.revoked_at IS NULL AND c.expires_at > ?`,
		hash, string(kind), time.Now().UnixNano(),
	)
	return scanCredentialRecord(row)
}

func (r *Credentials) List(ctx context.Context, userID entity.UserID) ([]entity.Credential, error) {
	rows, err := r.db.QueryContext(ctx, credentialSelect+`
		WHERE user_id = ? AND revoked_at IS NULL ORDER BY created_at DESC`, userID.String())
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()
	var out []entity.Credential
	for rows.Next() {
		c, err := scanCredential(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, wrap(rows.Err())
}

func (r *Credentials) Get(ctx context.Context, id entity.CredentialID, userID entity.UserID) (entity.Credential, error) {
	row := r.db.QueryRowContext(ctx, credentialSelect+` WHERE id = ? AND user_id = ?`, id.String(), userID.String())
	return scanCredential(row)
}

func (r *Credentials) Revoke(ctx context.Context, id entity.CredentialID, userID entity.UserID) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE credentials SET revoked_at = ?, updated_at = ?
		WHERE id = ? AND user_id = ? AND revoked_at IS NULL`,
		time.Now().UnixNano(), time.Now().UnixNano(), id.String(), userID.String(),
	)
	if err != nil {
		return wrap(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Credentials) RevokeAll(ctx context.Context, userID entity.UserID, except entity.CredentialID) error {
	now := time.Now().UnixNano()
	_, err := r.db.ExecContext(ctx, `
		UPDATE credentials SET revoked_at = ?, updated_at = ?
		WHERE user_id = ? AND revoked_at IS NULL AND id <> ?`,
		now, now, userID.String(), except.String(),
	)
	return wrap(err)
}

// TouchLastUsed records activity at most once per resolver interval. The
// predicate keeps concurrent requests from moving the timestamp backwards.
func (r *Credentials) TouchLastUsed(ctx context.Context, id entity.CredentialID, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE credentials SET last_used_at = ?
		WHERE id = ? AND (last_used_at IS NULL OR last_used_at < ?)`,
		now.UnixNano(), id.String(), now.UnixNano(),
	)
	return wrap(err)
}

// RevokeSessions signs out every browser session except the current one.
// API tokens are left alone; password changes use RevokeAll instead.
func (r *Credentials) RevokeSessions(ctx context.Context, userID entity.UserID, except entity.CredentialID) error {
	now := time.Now().UnixNano()
	_, err := r.db.ExecContext(ctx, `
		UPDATE credentials SET revoked_at = ?, updated_at = ?
		WHERE user_id = ? AND kind = ? AND revoked_at IS NULL AND id <> ?`,
		now, now, userID.String(), string(entity.CredentialKindSession), except.String(),
	)
	return wrap(err)
}

func (r *Credentials) DeleteExpired(ctx context.Context, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM credentials WHERE expires_at <= ?`, now.UnixNano())
	return wrap(err)
}

const credentialSelect = `SELECT id, user_id, kind, secret_hash, name, scopes, audience,
	expires_at, revoked_at, last_used_at, created_at, updated_at FROM credentials`

func scanCredential(row scanner) (entity.Credential, error) {
	var (
		id, userID, kind, name, scopes, audience string
		hash                                     []byte
		expires, created, updated                int64
		revoked, lastUsed                        sql.NullInt64
	)
	if err := row.Scan(&id, &userID, &kind, &hash, &name, &scopes, &audience,
		&expires, &revoked, &lastUsed, &created, &updated); err != nil {
		return entity.Credential{}, wrap(err)
	}
	parsedID, ok := entity.ParseCredentialID(id)
	if !ok {
		return entity.Credential{}, ErrNotFound
	}
	parsedUser, ok := entity.ParseUserID(userID)
	if !ok {
		return entity.Credential{}, ErrNotFound
	}
	var values []string
	if scopes != "" {
		if err := json.Unmarshal([]byte(scopes), &values); err != nil {
			return entity.Credential{}, err
		}
	}
	return entity.Credential{
		Base:       entity.Base[entity.CredentialID]{ID: parsedID, CreatedAt: time.Unix(0, created)},
		UserID:     parsedUser,
		Kind:       entity.CredentialKind(kind),
		SecretHash: hash,
		Name:       name,
		Scopes:     values,
		Audience:   audience,
		ExpiresAt:  time.Unix(0, expires),
		RevokedAt:  timeOfNull(revoked),
		LastUsedAt: timeOfNull(lastUsed),
		UpdatedAt:  time.Unix(0, updated),
	}, nil
}

func scanCredentialRecord(row scanner) (entity.CredentialRecord, error) {
	var (
		id, userID, kind, name, scopes, audience, role, status string
		hash                                                   []byte
		expires, created, updated                              int64
		revoked, lastUsed                                      sql.NullInt64
	)
	if err := row.Scan(&id, &userID, &kind, &hash, &name, &scopes, &audience,
		&expires, &revoked, &lastUsed, &created, &updated, &role, &status); err != nil {
		return entity.CredentialRecord{}, wrap(err)
	}
	parsedID, ok := entity.ParseCredentialID(id)
	if !ok {
		return entity.CredentialRecord{}, ErrNotFound
	}
	parsedUser, ok := entity.ParseUserID(userID)
	if !ok {
		return entity.CredentialRecord{}, ErrNotFound
	}
	var values []string
	if scopes != "" {
		if err := json.Unmarshal([]byte(scopes), &values); err != nil {
			return entity.CredentialRecord{}, err
		}
	}
	return entity.CredentialRecord{
		Credential: entity.Credential{
			Base:       entity.Base[entity.CredentialID]{ID: parsedID, CreatedAt: time.Unix(0, created)},
			UserID:     parsedUser,
			Kind:       entity.CredentialKind(kind),
			SecretHash: hash,
			Name:       name,
			Scopes:     values,
			Audience:   audience,
			ExpiresAt:  time.Unix(0, expires),
			RevokedAt:  timeOfNull(revoked),
			LastUsedAt: timeOfNull(lastUsed),
			UpdatedAt:  time.Unix(0, updated),
		},
		Role:   entity.UserRole(role),
		Status: entity.UserStatus(status),
	}, nil
}

func timeOfNull(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(0, v.Int64)
	return &t
}
