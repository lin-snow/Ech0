package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

type OAuthCodes struct{ db *sql.DB }

func NewOAuthCodes(db *sql.DB) *OAuthCodes { return &OAuthCodes{db: db} }

type OAuthCode struct {
	CodeHash      []byte
	ClientID      string
	UserID        entity.UserID
	RedirectURI   string
	Scopes        []string
	Audience      string
	CodeChallenge string
	ExpiresAt     time.Time
	ConsumedAt    *time.Time
	CreatedAt     time.Time
}

func (r *OAuthCodes) Create(ctx context.Context, code OAuthCode) error {
	scopes, err := json.Marshal(code.Scopes)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO oauth_codes (
			code_hash, client_id, user_id, redirect_uri, scopes, audience,
			code_challenge, expires_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		code.CodeHash, code.ClientID, code.UserID.String(), code.RedirectURI,
		string(scopes), code.Audience, code.CodeChallenge,
		code.ExpiresAt.UnixNano(), code.CreatedAt.UnixNano(),
	)
	return wrap(err)
}

// Lookup returns an unconsumed, unexpired code without spending it. The token
// endpoint verifies client, redirect, resource, and PKCE against this record
// before Consume makes the code single-use, so a bad verifier cannot burn a
// valid code.
func (r *OAuthCodes) Lookup(ctx context.Context, hash []byte, now time.Time) (OAuthCode, error) {
	row := r.db.QueryRowContext(ctx, oauthCodeSelect, hash)
	code, err := scanOAuthCode(row, now)
	if err != nil {
		return OAuthCode{}, err
	}
	code.CodeHash = hash
	return code, nil
}

func (r *OAuthCodes) Consume(ctx context.Context, hash []byte, now time.Time) (OAuthCode, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return OAuthCode{}, wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	code, err := scanOAuthCode(tx.QueryRowContext(ctx, oauthCodeSelect, hash), now)
	if err != nil {
		return OAuthCode{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE oauth_codes SET consumed_at = ? WHERE code_hash = ?`,
		now.UnixNano(), hash); err != nil {
		return OAuthCode{}, wrap(err)
	}
	if err := tx.Commit(); err != nil {
		return OAuthCode{}, wrap(err)
	}
	code.CodeHash = hash
	return code, nil
}

const oauthCodeSelect = `
	SELECT client_id, user_id, redirect_uri, scopes, audience, code_challenge,
		expires_at, consumed_at, created_at
	FROM oauth_codes WHERE code_hash = ?`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanOAuthCode(row rowScanner, now time.Time) (OAuthCode, error) {
	var (
		out              OAuthCode
		userID, scopes   string
		expires, created int64
		consumed         sql.NullInt64
	)
	if err := row.Scan(&out.ClientID, &userID, &out.RedirectURI, &scopes, &out.Audience,
		&out.CodeChallenge, &expires, &consumed, &created); err != nil {
		return OAuthCode{}, wrap(err)
	}
	if consumed.Valid || now.UnixNano() >= expires {
		return OAuthCode{}, ErrNotFound
	}
	parsed, ok := entity.ParseUserID(userID)
	if !ok {
		return OAuthCode{}, ErrNotFound
	}
	out.UserID = parsed
	out.ExpiresAt = time.Unix(0, expires)
	out.CreatedAt = time.Unix(0, created)
	if err := json.Unmarshal([]byte(scopes), &out.Scopes); err != nil {
		return OAuthCode{}, err
	}
	return out, nil
}
