package auth

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

// ErrOAuthReuse reports that a rotated refresh token was presented again.
var ErrOAuthReuse = entity.ErrOAuthReuse

// OAuthGrantService owns the storage boundary for OAuth codes and refresh
// tokens. HTTP handlers see application types, never repository rows.
type OAuthGrantService struct {
	codes   OAuthCodeStore
	refresh OAuthRefreshStore
}

func NewOAuthGrantService(codes OAuthCodeStore, refresh OAuthRefreshStore) *OAuthGrantService {
	return &OAuthGrantService{codes: codes, refresh: refresh}
}

func (s *OAuthGrantService) CreateCode(ctx context.Context, code OAuthCode) error {
	return s.codes.Create(ctx, OAuthCode{
		CodeHash:      code.CodeHash,
		ClientID:      code.ClientID,
		UserID:        code.UserID,
		RedirectURI:   code.RedirectURI,
		Scopes:        code.Scopes,
		Audience:      code.Audience,
		CodeChallenge: code.CodeChallenge,
		ExpiresAt:     code.ExpiresAt,
		CreatedAt:     code.CreatedAt,
	})
}

func (s *OAuthGrantService) LookupCode(ctx context.Context, hash []byte, now time.Time) (OAuthCode, error) {
	code, err := s.codes.Lookup(ctx, hash, now)
	if err != nil {
		return OAuthCode{}, err
	}
	return oauthCodeView(code), nil
}

func (s *OAuthGrantService) ConsumeCode(ctx context.Context, hash []byte, now time.Time) (OAuthCode, error) {
	code, err := s.codes.Consume(ctx, hash, now)
	if err != nil {
		return OAuthCode{}, err
	}
	return oauthCodeView(code), nil
}

func (s *OAuthGrantService) CreateRefresh(ctx context.Context, token OAuthRefreshToken) error {
	return s.refresh.Create(ctx, OAuthRefreshToken{
		TokenHash: token.TokenHash,
		FamilyID:  token.FamilyID,
		ClientID:  token.ClientID,
		UserID:    token.UserID,
		Scopes:    token.Scopes,
		Audience:  token.Audience,
		Status:    token.Status,
		ExpiresAt: token.ExpiresAt,
		CreatedAt: token.CreatedAt,
	})
}

func (s *OAuthGrantService) RotateRefresh(
	ctx context.Context,
	oldHash []byte,
	now time.Time,
	next OAuthRefreshToken,
) (OAuthRefreshToken, error) {
	old, err := s.refresh.Rotate(ctx, oldHash, now, OAuthRefreshToken{
		TokenHash: next.TokenHash,
		ExpiresAt: next.ExpiresAt,
		CreatedAt: next.CreatedAt,
	})
	if err != nil {
		return OAuthRefreshToken{}, err
	}
	return oauthRefreshView(old), nil
}

// LookupRefresh resolves a refresh token without rotating it. Revocation is
// the only caller: the token endpoint never trusts an inspect-only read.
func (s *OAuthGrantService) LookupRefresh(ctx context.Context, hash []byte) (OAuthRefreshToken, error) {
	token, err := s.refresh.Lookup(ctx, hash)
	if err != nil {
		return OAuthRefreshToken{}, err
	}
	return oauthRefreshView(token), nil
}

// RevokeByClient revokes every refresh grant one client holds for a user.
func (s *OAuthGrantService) RevokeByClient(ctx context.Context, userID entity.UserID, clientID string, now time.Time) error {
	return s.refresh.RevokeByClient(ctx, userID, clientID, now)
}

func (s *OAuthGrantService) RevokeFamily(ctx context.Context, familyID string, now time.Time) error {
	return s.refresh.RevokeFamily(ctx, familyID, now)
}

func oauthCodeView(code OAuthCode) OAuthCode {
	return OAuthCode{
		CodeHash:      code.CodeHash,
		ClientID:      code.ClientID,
		UserID:        code.UserID,
		RedirectURI:   code.RedirectURI,
		Scopes:        code.Scopes,
		Audience:      code.Audience,
		CodeChallenge: code.CodeChallenge,
		ExpiresAt:     code.ExpiresAt,
		CreatedAt:     code.CreatedAt,
	}
}

func oauthRefreshView(token OAuthRefreshToken) OAuthRefreshToken {
	return OAuthRefreshToken{
		TokenHash: token.TokenHash,
		FamilyID:  token.FamilyID,
		ClientID:  token.ClientID,
		UserID:    token.UserID,
		Scopes:    token.Scopes,
		Audience:  token.Audience,
		Status:    token.Status,
		ExpiresAt: token.ExpiresAt,
		CreatedAt: token.CreatedAt,
	}
}
