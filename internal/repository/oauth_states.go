package repository

import (
	"context"
	"database/sql"
	"time"
)

type OAuthStates struct {
	db *sql.DB
}

func NewOAuthStates(db *sql.DB) *OAuthStates { return &OAuthStates{db: db} }

type OAuthLoginState struct {
	StateHash   []byte
	Provider    string
	Verifier    string
	Nonce       string
	RedirectURI string
	ExpiresAt   time.Time
	CreatedAt   time.Time
}

func (r *OAuthStates) Create(ctx context.Context, state OAuthLoginState) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO oauth_login_states (state_hash, provider, verifier, redirect_uri, expires_at, created_at, nonce)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		state.StateHash, state.Provider, state.Verifier, state.RedirectURI,
		state.ExpiresAt.UnixNano(), state.CreatedAt.UnixNano(), state.Nonce,
	)
	return wrap(err)
}

func (r *OAuthStates) Consume(ctx context.Context, hash []byte, now time.Time) (OAuthLoginState, error) {
	var state OAuthLoginState
	var expires, created int64
	err := r.db.QueryRowContext(ctx, `
		SELECT state_hash, provider, verifier, redirect_uri, expires_at, created_at, nonce
		FROM oauth_login_states WHERE state_hash = ? AND expires_at > ?`,
		hash, now.UnixNano(),
	).Scan(&state.StateHash, &state.Provider, &state.Verifier, &state.RedirectURI, &expires, &created, &state.Nonce)
	if err != nil {
		return OAuthLoginState{}, wrap(err)
	}
	state.ExpiresAt = time.Unix(0, expires)
	state.CreatedAt = time.Unix(0, created)
	_, _ = r.db.ExecContext(ctx, `DELETE FROM oauth_login_states WHERE state_hash = ?`, hash)
	return state, nil
}
