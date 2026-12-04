package service

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/setting"
)

const oauthLoginStateTTL = 10 * time.Minute

type OAuthLoginService struct {
	settings  *SettingService
	users     *repository.Users
	identites *repository.AuthIdentities
	states    *repository.OAuthStates
	auth      *AuthService
	now       func() time.Time
}

func NewOAuthLoginService(
	settings *SettingService,
	users *repository.Users,
	identities *repository.AuthIdentities,
	states *repository.OAuthStates,
	auth *AuthService,
) *OAuthLoginService {
	return &OAuthLoginService{settings: settings, users: users, identites: identities, states: states, auth: auth, now: time.Now}
}

func (s *OAuthLoginService) Start(ctx context.Context, provider string) (string, error) {
	cfg, err := s.config(provider)
	if err != nil {
		return "", err
	}
	state, err := randomToken(32)
	if err != nil {
		return "", apierror.Internal(err)
	}
	nonce := ""
	if cfg.IsOIDC {
		nonce, err = randomToken(32)
		if err != nil {
			return "", apierror.Internal(err)
		}
	}
	now := s.now().UTC()
	if err := s.states.Create(ctx, repository.OAuthLoginState{
		StateHash: authn.HashSecret(state), Provider: cfg.Provider,
		RedirectURI: cfg.config.RedirectURL, Nonce: nonce,
		ExpiresAt: now.Add(oauthLoginStateTTL), CreatedAt: now,
	}); err != nil {
		return "", err
	}
	options := []oauth2.AuthCodeOption{}
	if nonce != "" {
		options = append(options, oauth2.SetAuthURLParam("nonce", nonce))
	}
	return cfg.config.AuthCodeURL(state, options...), nil
}

func (s *OAuthLoginService) Callback(ctx context.Context, provider, state, code string) (AuthResult, error) {
	cfg, err := s.config(provider)
	if err != nil {
		return AuthResult{}, err
	}
	if state == "" || code == "" {
		return AuthResult{}, apierror.InvalidField("state", "state and code are required")
	}
	stored, err := s.states.Consume(ctx, authn.HashSecret(state), s.now().UTC())
	if err != nil {
		return AuthResult{}, apierror.Unauthenticated("oauth state is invalid or expired")
	}
	token, err := cfg.config.Exchange(ctx, code)
	if err != nil {
		return AuthResult{}, apierror.Unauthenticated("oauth code exchange failed")
	}
	profile, err := s.profile(ctx, cfg, token, stored.Nonce)
	if err != nil {
		return AuthResult{}, err
	}
	identity, err := s.identites.Get(ctx, cfg.Provider, profile.Subject)
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return AuthResult{}, err
		}
		user, createErr := s.provision(ctx, profile, cfg.Provider)
		if createErr != nil {
			return AuthResult{}, createErr
		}
		return s.auth.IssueSession(ctx, user.ID)
	}
	return s.auth.IssueSession(ctx, identity.UserID)
}

func (s *OAuthLoginService) config(provider string) (oauthConfig, error) {
	if s.settings == nil {
		return oauthConfig{}, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "oauth is not configured")
	}
	raw, ok := setting.Value[setting.OAuth2](s.settings.Snapshot(), setting.KeyOAuth2)
	if !ok || !raw.Enabled {
		return oauthConfig{}, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "oauth is disabled")
	}
	if provider != "" && !strings.EqualFold(provider, raw.Provider) {
		return oauthConfig{}, apierror.NotFound("oauth provider", provider)
	}
	if raw.ClientID == "" || raw.AuthURL == "" || raw.TokenURL == "" || raw.RedirectURL == "" {
		return oauthConfig{}, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "oauth is not fully configured")
	}
	scopes := strings.Fields(raw.Scopes)
	if len(scopes) == 0 && raw.IsOIDC {
		scopes = []string{"openid", "profile", "email"}
	}
	return oauthConfig{
		Provider:    raw.Provider,
		ClientID:    raw.ClientID,
		UserInfoURL: raw.UserInfoURL,
		IsOIDC:      raw.IsOIDC,
		Issuer:      raw.Issuer,
		JWKSURL:     raw.JWKSURL,
		config: &oauth2.Config{
			ClientID:     raw.ClientID,
			ClientSecret: raw.ClientSecret,
			RedirectURL:  raw.RedirectURL,
			Scopes:       scopes,
			Endpoint:     oauth2.Endpoint{AuthURL: raw.AuthURL, TokenURL: raw.TokenURL},
		},
	}, nil
}

type oauthConfig struct {
	Provider    string
	ClientID    string
	UserInfoURL string
	IsOIDC      bool
	Issuer      string
	JWKSURL     string
	config      *oauth2.Config
}

type oauthProfile struct {
	Subject  string
	Username string
	Email    string
}

func (s *OAuthLoginService) profile(ctx context.Context, cfg oauthConfig, token *oauth2.Token, nonce string) (oauthProfile, error) {
	if cfg.IsOIDC {
		return s.oidcProfile(ctx, cfg, token, nonce)
	}
	if cfg.UserInfoURL == "" {
		return oauthProfile{}, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "oauth userinfo URL is not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.UserInfoURL, nil)
	if err != nil {
		return oauthProfile{}, apierror.Internal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return oauthProfile{}, apierror.FailedPrecondition(apierror.ReasonUnavailable, "oauth userinfo request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return oauthProfile{}, apierror.Unauthenticated("oauth userinfo rejected")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return oauthProfile{}, apierror.Internal(err)
	}
	var raw struct {
		Subject           string `json:"sub"`
		PreferredUsername string `json:"preferred_username"`
		Username          string `json:"username"`
		Name              string `json:"name"`
		Email             string `json:"email"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return oauthProfile{}, apierror.Unauthenticated("oauth userinfo is invalid")
	}
	subject := strings.TrimSpace(raw.Subject)
	if subject == "" {
		return oauthProfile{}, apierror.Unauthenticated("oauth userinfo has no subject")
	}
	username := raw.PreferredUsername
	if username == "" {
		username = raw.Username
	}
	if username == "" {
		username = raw.Name
	}
	if username == "" {
		username = strings.Split(raw.Email, "@")[0]
	}
	return oauthProfile{Subject: subject, Username: username, Email: raw.Email}, nil
}

func (s *OAuthLoginService) oidcProfile(ctx context.Context, cfg oauthConfig, token *oauth2.Token, nonce string) (oauthProfile, error) {
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return oauthProfile{}, apierror.Unauthenticated("oidc response is missing id_token")
	}
	verifier, err := s.oidcVerifier(ctx, cfg)
	if err != nil {
		return oauthProfile{}, err
	}
	idToken, err := verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return oauthProfile{}, apierror.Unauthenticated("id_token verification failed")
	}
	if nonce == "" || subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
		return oauthProfile{}, apierror.Unauthenticated("id_token nonce mismatch")
	}
	var claims struct {
		Email             string `json:"email"`
		PreferredUsername string `json:"preferred_username"`
		Username          string `json:"username"`
		Name              string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return oauthProfile{}, apierror.Unauthenticated("id_token claims are invalid")
	}
	username := claims.PreferredUsername
	if username == "" {
		username = claims.Username
	}
	if username == "" {
		username = claims.Name
	}
	if username == "" {
		username = strings.Split(claims.Email, "@")[0]
	}
	return oauthProfile{Subject: idToken.Subject, Username: username, Email: claims.Email}, nil
}

func (s *OAuthLoginService) oidcVerifier(ctx context.Context, cfg oauthConfig) (*oidc.IDTokenVerifier, error) {
	if cfg.Issuer == "" {
		return nil, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "oidc issuer is not configured")
	}
	if cfg.JWKSURL != "" {
		return oidc.NewVerifier(cfg.Issuer, oidc.NewRemoteKeySet(ctx, cfg.JWKSURL), &oidc.Config{ClientID: cfg.ClientID}), nil
	}
	provider, err := oidc.NewProvider(ctx, cfg.Issuer)
	if err != nil {
		return nil, apierror.FailedPrecondition(apierror.ReasonUnavailable, "oidc discovery failed")
	}
	return provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}), nil
}

func (s *OAuthLoginService) provision(ctx context.Context, profile oauthProfile, provider string) (entity.User, error) {
	base := sanitizeUsername(profile.Username)
	if base == "" {
		base = "user"
	}
	username := base
	for i := 2; i < 100; i++ {
		if _, err := s.users.GetByUsername(ctx, username); errors.Is(err, repository.ErrNotFound) {
			break
		} else if err != nil {
			return entity.User{}, err
		}
		username = fmt.Sprintf("%s%d", base, i)
	}
	now := s.now().UTC()
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.New()), now),
		Username: username,
		Email:    strings.ToLower(strings.TrimSpace(profile.Email)),
		Role:     entity.UserRoleMember,
		Status:   entity.UserStatusActive,
	}
	identity := entity.AuthIdentity{
		Base:     entity.Base[entity.AuthIdentityID]{ID: entity.AuthIdentityID(uuid.New()), CreatedAt: now},
		UserID:   user.ID,
		Provider: provider,
		Subject:  profile.Subject,
	}
	if err := s.users.CreateWithIdentity(ctx, user, identity); err != nil {
		return entity.User{}, err
	}
	return user, nil
}

func sanitizeUsername(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var out strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			out.WriteRune(r)
		}
		if out.Len() == 32 {
			break
		}
	}
	return out.String()
}
