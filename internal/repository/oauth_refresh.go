package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

// OAuthRefreshTokens stores opaque refresh tokens. A token is single-use:
// Rotate marks the old row rotated and inserts the replacement in one
// transaction. Presenting a rotated token revokes the whole family.
type OAuthRefreshTokens struct{ db *sql.DB }

func NewOAuthRefreshTokens(db *sql.DB) *OAuthRefreshTokens {
	return &OAuthRefreshTokens{db: db}
}

type OAuthRefreshToken struct {
	TokenHash []byte
	FamilyID  string
	ClientID  string
	UserID    entity.UserID
	Scopes    []string
	Audience  string
	ExpiresAt time.Time
	CreatedAt time.Time
}

func (r *OAuthRefreshTokens) Create(ctx context.Context, token OAuthRefreshToken) error {
	scopes, err := json.Marshal(token.Scopes)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO oauth_refresh_tokens (
			token_hash, family_id, client_id, user_id, scopes, audience,
			status, expires_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, 'active', ?, ?)`,
		token.TokenHash, token.FamilyID, token.ClientID, token.UserID.String(),
		string(scopes), token.Audience, token.ExpiresAt.UnixNano(), token.CreatedAt.UnixNano(),
	)
	return wrap(err)
}

// Rotate consumes oldHash and inserts next. If oldHash was already rotated,
// the entire token family is revoked and ErrOAuthReuse is returned.
func (r *OAuthRefreshTokens) Rotate(
	ctx context.Context,
	oldHash []byte,
	now time.Time,
	next OAuthRefreshToken,
) (OAuthRefreshToken, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return OAuthRefreshToken{}, wrap(err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		old              OAuthRefreshToken
		userID, scopes   string
		status           string
		expires, created int64
	)
	err = tx.QueryRowContext(ctx, `
		SELECT family_id, client_id, user_id, scopes, audience, status,
			expires_at, created_at
		FROM oauth_refresh_tokens WHERE token_hash = ?`, oldHash,
	).Scan(&old.FamilyID, &old.ClientID, &userID, &scopes, &old.Audience,
		&status, &expires, &created)
	if err != nil {
		return OAuthRefreshToken{}, wrap(err)
	}
	parsed, ok := entity.ParseUserID(userID)
	if !ok {
		return OAuthRefreshToken{}, ErrNotFound
	}
	old.UserID = parsed
	old.TokenHash = oldHash
	old.ExpiresAt = time.Unix(0, expires)
	old.CreatedAt = time.Unix(0, created)
	if err := json.Unmarshal([]byte(scopes), &old.Scopes); err != nil {
		return OAuthRefreshToken{}, err
	}
	if status == "rotated" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE oauth_refresh_tokens SET status = 'revoked'
			WHERE family_id = ? AND status IN ('active', 'rotated')`, old.FamilyID); err != nil {
			return OAuthRefreshToken{}, wrap(err)
		}
		if err := tx.Commit(); err != nil {
			return OAuthRefreshToken{}, wrap(err)
		}
		return OAuthRefreshToken{}, ErrOAuthReuse
	}
	if status != "active" || now.UnixNano() >= expires {
		return OAuthRefreshToken{}, ErrNotFound
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE oauth_refresh_tokens SET status = 'rotated', rotated_at = ?
		WHERE token_hash = ? AND status = 'active'`, now.UnixNano(), oldHash)
	if err != nil {
		return OAuthRefreshToken{}, wrap(err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return OAuthRefreshToken{}, ErrNotFound
	}
	nextScopes, err := json.Marshal(next.Scopes)
	if err != nil {
		return OAuthRefreshToken{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO oauth_refresh_tokens (
			token_hash, family_id, client_id, user_id, scopes, audience,
			status, expires_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, 'active', ?, ?)`,
		next.TokenHash, old.FamilyID, old.ClientID, old.UserID.String(),
		string(nextScopes), old.Audience, next.ExpiresAt.UnixNano(), next.CreatedAt.UnixNano(),
	); err != nil {
		return OAuthRefreshToken{}, wrap(err)
	}
	if err := tx.Commit(); err != nil {
		return OAuthRefreshToken{}, wrap(err)
	}
	return old, nil
}

func (r *OAuthRefreshTokens) RevokeFamily(ctx context.Context, familyID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE oauth_refresh_tokens SET status = 'revoked'
		WHERE family_id = ? AND status IN ('active', 'rotated')`, familyID)
	return wrap(err)
}
