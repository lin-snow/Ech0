package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/auth"
)

// OAuthRefreshTokens stores opaque refresh tokens. A token is single-use:
// Rotate marks the old row rotated and inserts the replacement in one
// transaction. Presenting a rotated token revokes the whole family.
type OAuthRefreshTokens struct{ kernel }

func (r *OAuthRefreshTokens) Create(ctx context.Context, token auth.OAuthRefreshToken) error {
	scopes, err := json.Marshal(token.Scopes)
	if err != nil {
		return err
	}
	return wrap(r.q.CreateRefreshToken(ctx, sqlcgen.CreateRefreshTokenParams{
		TokenHash: token.TokenHash,
		FamilyID:  token.FamilyID,
		ClientID:  token.ClientID,
		UserID:    token.UserID.String(),
		Scopes:    string(scopes),
		Audience:  token.Audience,
		ExpiresAt: token.ExpiresAt.UnixMilli(),
		CreatedAt: token.CreatedAt.UnixMilli(),
	}))
}

// Rotate consumes oldHash and inserts next. If oldHash was already rotated,
// the entire token family is revoked and entity.ErrOAuthReuse is returned. The
// revocation commits even though the call fails.
func (r *OAuthRefreshTokens) Rotate(
	ctx context.Context,
	oldHash []byte,
	now time.Time,
	next auth.OAuthRefreshToken,
) (auth.OAuthRefreshToken, error) {
	var (
		out   auth.OAuthRefreshToken
		reuse bool
	)
	err := r.withTx(ctx, func(q *sqlcgen.Queries) error {
		row, err := q.GetRefreshToken(ctx, oldHash)
		if err != nil {
			return wrap(err)
		}
		old, err := refreshTokenFromRow(row, oldHash)
		if err != nil {
			return err
		}
		if row.Status == "rotated" {
			if err := q.RevokeTokenFamily(ctx, sqlcgen.RevokeTokenFamilyParams{
				FamilyID: old.FamilyID,
				Now:      milliPtr(now),
			}); err != nil {
				return wrap(err)
			}
			reuse = true
			return nil
		}
		if row.Status != "active" || now.UnixMilli() >= old.ExpiresAt.UnixMilli() {
			return entity.ErrNotFound
		}
		n, err := q.RotateRefreshToken(ctx, sqlcgen.RotateRefreshTokenParams{
			Now:       milliPtr(now),
			TokenHash: oldHash,
		})
		if err != nil {
			return wrap(err)
		}
		if n != 1 {
			return entity.ErrNotFound
		}
		scopes, err := json.Marshal(next.Scopes)
		if err != nil {
			return err
		}
		if err := q.CreateRefreshToken(ctx, sqlcgen.CreateRefreshTokenParams{
			TokenHash: next.TokenHash,
			FamilyID:  old.FamilyID,
			ClientID:  old.ClientID,
			UserID:    old.UserID.String(),
			Scopes:    string(scopes),
			Audience:  old.Audience,
			ExpiresAt: next.ExpiresAt.UnixMilli(),
			CreatedAt: next.CreatedAt.UnixMilli(),
		}); err != nil {
			return wrap(err)
		}
		out = old
		return nil
	})
	if err != nil {
		return auth.OAuthRefreshToken{}, err
	}
	if reuse {
		return auth.OAuthRefreshToken{}, entity.ErrOAuthReuse
	}
	return out, nil
}

// Lookup returns a refresh token by hash in any status. Revocation needs the
// client binding and family before it decides what to revoke.
func (r *OAuthRefreshTokens) Lookup(ctx context.Context, hash []byte) (auth.OAuthRefreshToken, error) {
	row, err := r.q.GetRefreshToken(ctx, hash)
	if err != nil {
		return auth.OAuthRefreshToken{}, wrap(err)
	}
	return refreshTokenFromRow(row, hash)
}

// RevokeByClient revokes every refresh grant one client holds for a user.
func (r *OAuthRefreshTokens) RevokeByClient(ctx context.Context, userID entity.UserID, clientID string, now time.Time) error {
	_, err := r.q.RevokeClientRefreshTokens(ctx, sqlcgen.RevokeClientRefreshTokensParams{
		Now:      milliPtr(now),
		ClientID: clientID,
		UserID:   userID.String(),
	})
	return wrap(err)
}

func (r *OAuthRefreshTokens) RevokeFamily(ctx context.Context, familyID string, now time.Time) error {
	return wrap(r.q.RevokeTokenFamily(ctx, sqlcgen.RevokeTokenFamilyParams{
		FamilyID: familyID,
		Now:      milliPtr(now),
	}))
}

// DeleteExpired removes refresh tokens whose lifetime has ended. Rotated and
// revoked rows stay until then so reuse detection can still name the family.
func (r *OAuthRefreshTokens) DeleteExpired(ctx context.Context, now time.Time) error {
	return wrap(r.q.DeleteExpiredRefreshTokens(ctx, now.UnixMilli()))
}

func refreshTokenFromRow(row sqlcgen.GetRefreshTokenRow, hash []byte) (auth.OAuthRefreshToken, error) {
	parsed, ok := entity.ParseUserID(row.UserID)
	if !ok {
		return auth.OAuthRefreshToken{}, entity.ErrNotFound
	}
	out := auth.OAuthRefreshToken{
		TokenHash: hash,
		FamilyID:  row.FamilyID,
		ClientID:  row.ClientID,
		UserID:    parsed,
		Audience:  row.Audience,
		Status:    row.Status,
		ExpiresAt: time.UnixMilli(row.ExpiresAt),
		CreatedAt: time.UnixMilli(row.CreatedAt),
	}
	if err := json.Unmarshal([]byte(row.Scopes), &out.Scopes); err != nil {
		return auth.OAuthRefreshToken{}, err
	}
	return out, nil
}
