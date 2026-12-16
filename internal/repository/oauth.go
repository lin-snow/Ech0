package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/auth"
)

type OAuthCodes struct{ kernel }

func (r *OAuthCodes) Create(ctx context.Context, code auth.OAuthCode) error {
	scopes, err := json.Marshal(code.Scopes)
	if err != nil {
		return err
	}
	return wrap(r.q.CreateOAuthCode(ctx, sqlcgen.CreateOAuthCodeParams{
		CodeHash:      code.CodeHash,
		ClientID:      code.ClientID,
		UserID:        code.UserID.String(),
		RedirectUri:   code.RedirectURI,
		Scopes:        string(scopes),
		Audience:      code.Audience,
		CodeChallenge: code.CodeChallenge,
		ExpiresAt:     code.ExpiresAt.UnixMilli(),
		CreatedAt:     code.CreatedAt.UnixMilli(),
	}))
}

// Lookup returns an unconsumed, unexpired code without spending it. The token
// endpoint verifies client, redirect, resource, and PKCE against this record
// before Consume makes the code single-use, so a bad verifier cannot burn a
// valid code.
func (r *OAuthCodes) Lookup(ctx context.Context, hash []byte, now time.Time) (auth.OAuthCode, error) {
	row, err := r.q.GetOAuthCode(ctx, hash)
	if err != nil {
		return auth.OAuthCode{}, wrap(err)
	}
	return oauthCodeFromRow(row, hash, now)
}

func (r *OAuthCodes) Consume(ctx context.Context, hash []byte, now time.Time) (auth.OAuthCode, error) {
	return withTxValue(ctx, r.kernel, func(q *sqlcgen.Queries) (auth.OAuthCode, error) {
		row, err := q.GetOAuthCode(ctx, hash)
		if err != nil {
			return auth.OAuthCode{}, wrap(err)
		}
		code, err := oauthCodeFromRow(row, hash, now)
		if err != nil {
			return auth.OAuthCode{}, err
		}
		n, err := q.ConsumeOAuthCode(ctx, sqlcgen.ConsumeOAuthCodeParams{
			Now:      milliPtr(now),
			CodeHash: hash,
		})
		if err != nil {
			return auth.OAuthCode{}, wrap(err)
		}
		if n == 0 {
			return auth.OAuthCode{}, entity.ErrNotFound
		}
		return code, nil
	})
}

func oauthCodeFromRow(row sqlcgen.GetOAuthCodeRow, hash []byte, now time.Time) (auth.OAuthCode, error) {
	if row.ConsumedAt != nil || now.UnixMilli() >= row.ExpiresAt {
		return auth.OAuthCode{}, entity.ErrNotFound
	}
	parsed, ok := entity.ParseUserID(row.UserID)
	if !ok {
		return auth.OAuthCode{}, entity.ErrNotFound
	}
	out := auth.OAuthCode{
		CodeHash:      hash,
		ClientID:      row.ClientID,
		UserID:        parsed,
		RedirectURI:   row.RedirectUri,
		Audience:      row.Audience,
		CodeChallenge: row.CodeChallenge,
		ExpiresAt:     time.UnixMilli(row.ExpiresAt),
		ConsumedAt:    timeOf(row.ConsumedAt),
		CreatedAt:     time.UnixMilli(row.CreatedAt),
	}
	if err := json.Unmarshal([]byte(row.Scopes), &out.Scopes); err != nil {
		return auth.OAuthCode{}, err
	}
	return out, nil
}

// DeleteExpired removes authorization codes whose lifetime has ended,
// consumed or not: a consumed code has no audit value once it expires.
func (r *OAuthCodes) DeleteExpired(ctx context.Context, now time.Time) error {
	return wrap(r.q.DeleteExpiredOAuthCodes(ctx, now.UnixMilli()))
}
