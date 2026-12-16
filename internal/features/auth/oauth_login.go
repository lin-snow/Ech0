package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"uuid"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"google.golang.org/grpc/codes"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
)

const oauthLoginStateTTL = 10 * time.Minute

// reasonOAuthIdentityUnlinked is the stable wire sub-case for a provider
// sign-in whose identity is unknown and auto-provisioning is off.
const reasonOAuthIdentityUnlinked apierror.Reason = "OAUTH_IDENTITY_UNLINKED"

type OAuthLoginService struct {
	settings  Settings
	users     UserStore
	identites IdentityStore
	passkeys  PasskeyStore
	states    OAuthStateStore
	auth      *AuthService
	client    *http.Client
	now       func() time.Time
}

func NewOAuthLoginService(
	settings Settings,
	users UserStore,
	identities IdentityStore,
	passkeys PasskeyStore,
	states OAuthStateStore,
	auth *AuthService,
	client *http.Client,
) *OAuthLoginService {
	if client == nil {
		client = http.DefaultClient
	}
	return &OAuthLoginService{
		settings: settings, users: users, identites: identities, passkeys: passkeys,
		states: states, auth: auth, client: client, now: time.Now,
	}
}

// OAuthStartOptions are the RP-driven hints carried through the upstream
// redirect. They are re-emitted verbatim; the provider, not this server,
// decides how to enforce them.
type OAuthStartOptions struct {
	// LinkUserID turns the flow into "add this provider to my account".
	LinkUserID *entity.UserID
	// StepUpUserID and StepUpCredentialID turn the flow into a freshness
	// refresh for the acting session. The callback must not issue a cookie.
	StepUpUserID       *entity.UserID
	StepUpCredentialID *entity.CredentialID
	// ReturnTo is the same-origin path the browser returns to after step-up
	// or after a link.
	ReturnTo  string
	LoginHint string
	Prompt    string
	ACRValues string
	MaxAge    *int
}

// OAuthCallbackResult is either a completed sign-in/link or a step-up proof.
// Auth is set for a sign-in or a completed link; StepUp only for a freshness
// refresh. LinkReturnTo names where a completed link returns.
type OAuthCallbackResult struct {
	Auth *AuthResult
	// LinkReturnTo is the same-origin path the browser returns to after a
	// successful identity link. Empty for an ordinary sign-in.
	LinkReturnTo string
	StepUp       *OAuthStepUp
}

// OAuthStepUp is a verified provider identity bound to an existing session.
type OAuthStepUp struct {
	UserID       entity.UserID
	CredentialID entity.CredentialID
	ReturnTo     string
}

func (s *OAuthLoginService) Start(ctx context.Context, provider string, opts OAuthStartOptions) (string, error) {
	cfg, err := s.config(provider)
	if err != nil {
		return "", err
	}
	if (opts.StepUpUserID == nil) != (opts.StepUpCredentialID == nil) {
		return "", apierror.InvalidField("step_up", "requires a bound session")
	}
	if opts.StepUpUserID != nil && opts.LinkUserID != nil {
		return "", apierror.InvalidField("step_up", "cannot be combined with link")
	}
	returnTo := strings.TrimSpace(opts.ReturnTo)
	if opts.StepUpUserID != nil && returnTo == "" {
		returnTo = "/"
	}
	rawState, err := randomToken()
	if err != nil {
		return "", apierror.Internal(err)
	}
	// The prefix lets the callback route a failure back to the step-up
	// surface even when the state row was never consumed.
	state := rawState
	if opts.StepUpUserID != nil {
		state = "su_" + rawState
	}
	if opts.LinkUserID != nil {
		state = "lk_" + rawState
	}
	// PKCE binds the code exchange to this browser even when the provider
	// delivers the code through a referrer or a shared redirect URI.
	verifier, err := randomToken()
	if err != nil {
		return "", apierror.Internal(err)
	}
	nonce := ""
	if cfg.IsOIDC {
		nonce, err = randomToken()
		if err != nil {
			return "", apierror.Internal(err)
		}
	}
	now := s.now().UTC()
	if err := s.states.Create(ctx, OAuthLoginState{
		StateHash: authn.HashSecret(state), Provider: cfg.Provider,
		Verifier: verifier, RedirectURI: cfg.config.RedirectURL, Nonce: nonce,
		LinkUserID:         opts.LinkUserID,
		StepUpUserID:       opts.StepUpUserID,
		StepUpCredentialID: opts.StepUpCredentialID,
		ReturnTo:           returnTo,
		ExpiresAt:          now.Add(oauthLoginStateTTL), CreatedAt: now,
	}); err != nil {
		return "", err
	}
	options := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier)}
	if nonce != "" {
		options = append(options, oauth2.SetAuthURLParam("nonce", nonce))
	}
	if hint := strings.TrimSpace(opts.LoginHint); hint != "" {
		options = append(options, oauth2.SetAuthURLParam("login_hint", hint))
	}
	if prompt := strings.TrimSpace(opts.Prompt); prompt != "" {
		options = append(options, oauth2.SetAuthURLParam("prompt", prompt))
	}
	if acr := strings.TrimSpace(opts.ACRValues); acr != "" {
		options = append(options, oauth2.SetAuthURLParam("acr_values", acr))
	}
	if opts.MaxAge != nil {
		options = append(options, oauth2.SetAuthURLParam("max_age", strconv.Itoa(*opts.MaxAge)))
	}
	return cfg.config.AuthCodeURL(state, options...), nil
}

func (s *OAuthLoginService) Callback(ctx context.Context, provider, state, code string) (OAuthCallbackResult, error) {
	cfg, err := s.config(provider)
	if err != nil {
		return OAuthCallbackResult{}, err
	}
	if state == "" || code == "" {
		return OAuthCallbackResult{}, apierror.InvalidField("state", "state and code are required")
	}
	stored, err := s.states.Consume(ctx, authn.HashSecret(state), s.now().UTC())
	if err != nil {
		return OAuthCallbackResult{}, apierror.Unauthenticated("oauth state is invalid or expired")
	}
	token, err := cfg.config.Exchange(
		context.WithValue(ctx, oauth2.HTTPClient, s.client),
		code,
		oauth2.VerifierOption(stored.Verifier),
	)
	if err != nil {
		return OAuthCallbackResult{}, apierror.Unauthenticated("oauth code exchange failed")
	}
	profile, err := s.profile(ctx, cfg, token, stored.Nonce)
	if err != nil {
		return OAuthCallbackResult{}, err
	}
	if stored.StepUpUserID != nil {
		if stored.StepUpCredentialID == nil {
			return OAuthCallbackResult{}, apierror.Unauthenticated("oauth step-up state is incomplete")
		}
		identity, lookupErr := s.identites.Get(ctx, cfg.Provider, profile.Subject)
		if lookupErr != nil {
			if errors.Is(lookupErr, entity.ErrNotFound) {
				return OAuthCallbackResult{}, apierror.Unauthenticated("oauth identity is not linked to this account")
			}
			return OAuthCallbackResult{}, lookupErr
		}
		if identity.UserID != *stored.StepUpUserID {
			return OAuthCallbackResult{}, apierror.Unauthenticated("oauth identity is not linked to this account")
		}
		return OAuthCallbackResult{StepUp: &OAuthStepUp{
			UserID:       *stored.StepUpUserID,
			CredentialID: *stored.StepUpCredentialID,
			ReturnTo:     stored.ReturnTo,
		}}, nil
	}
	if stored.LinkUserID != nil {
		result, linkErr := s.link(ctx, cfg.Provider, *stored.LinkUserID, profile.Subject)
		if linkErr != nil {
			return OAuthCallbackResult{}, linkErr
		}
		return OAuthCallbackResult{
			Auth:         &result,
			LinkReturnTo: stored.ReturnTo,
		}, nil
	}
	identity, err := s.identites.Get(ctx, cfg.Provider, profile.Subject)
	if err != nil {
		if !errors.Is(err, entity.ErrNotFound) {
			return OAuthCallbackResult{}, err
		}
		if !cfg.AutoProvision {
			return OAuthCallbackResult{}, oauthIdentityUnlinked()
		}
		user, createErr := s.provision(ctx, profile, cfg.Provider)
		if createErr != nil {
			return OAuthCallbackResult{}, createErr
		}
		result, issueErr := s.auth.IssueSession(ctx, user.ID)
		if issueErr != nil {
			return OAuthCallbackResult{}, issueErr
		}
		return oauthAuthResult(result), nil
	}
	result, err := s.auth.IssueSession(ctx, identity.UserID)
	if err != nil {
		return OAuthCallbackResult{}, err
	}
	return oauthAuthResult(result), nil
}

func oauthAuthResult(result AuthResult) OAuthCallbackResult {
	return OAuthCallbackResult{Auth: &result}
}

// link attaches a provider identity to an account that is already signed in.
// It never merges accounts and never signs in a different user.
func (s *OAuthLoginService) link(
	ctx context.Context,
	provider string,
	userID entity.UserID,
	subject string,
) (AuthResult, error) {
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return AuthResult{}, err
	}
	if user.Status != entity.UserStatusActive {
		return AuthResult{}, apierror.Unauthenticated("account is disabled")
	}
	existing, err := s.identites.Get(ctx, provider, subject)
	if err == nil {
		if existing.UserID != userID {
			return AuthResult{}, apierror.AlreadyExists("identity", provider)
		}
		return s.auth.IssueSession(ctx, userID)
	}
	if !errors.Is(err, entity.ErrNotFound) {
		return AuthResult{}, err
	}
	now := s.now().UTC()
	identity := entity.AuthIdentity{
		Base:     entity.Base[entity.AuthIdentityID]{ID: entity.AuthIdentityID(uuid.New()), CreatedAt: now},
		UserID:   userID,
		Provider: provider,
		Subject:  subject,
	}
	if err := s.identites.Create(ctx, identity); err != nil {
		return AuthResult{}, err
	}
	return s.auth.IssueSession(ctx, userID)
}

// Identities lists the provider accounts bound to the acting user.
func (s *OAuthLoginService) Identities(ctx context.Context, actor authz.Actor) ([]entity.AuthIdentity, error) {
	if err := authz.Authorize(actor, authz.IdentityRead, authz.Resource{}); err != nil {
		return nil, err
	}
	return s.identites.ListByUser(ctx, actor.UserID())
}

// Unlink removes one provider identity from the acting user. It refuses to
// remove the last way into the account, matching passkey deletion.
func (s *OAuthLoginService) Unlink(ctx context.Context, actor authz.Actor, id entity.AuthIdentityID) error {
	if err := authz.Authorize(actor, authz.IdentityRevoke, authz.Resource{}); err != nil {
		return err
	}
	identities, err := s.identites.ListByUser(ctx, actor.UserID())
	if err != nil {
		return err
	}
	found := false
	for _, identity := range identities {
		if identity.ID == id {
			found = true
			break
		}
	}
	if !found {
		return apierror.NotFound("identity", id.Format())
	}
	if len(identities) <= 1 {
		hasPassword, err := s.auth.HasPassword(ctx, actor.UserID())
		if err != nil {
			return err
		}
		hasPasskey := false
		if s.passkeys != nil {
			passkeys, err := s.passkeys.ListPasskeys(ctx, actor.UserID())
			if err != nil {
				return err
			}
			hasPasskey = len(passkeys) > 0
		}
		if !hasPassword && !hasPasskey {
			return apierror.FailedPrecondition(
				apierror.ReasonPreconditionFailed,
				"cannot remove the last sign-in method",
			)
		}
	}
	return s.identites.Delete(ctx, id, actor.UserID())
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
		Provider:      raw.Provider,
		ClientID:      raw.ClientID,
		UserInfoURL:   raw.UserInfoURL,
		IsOIDC:        raw.IsOIDC,
		Issuer:        raw.Issuer,
		JWKSURL:       raw.JWKSURL,
		AutoProvision: raw.AutoProvision,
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
	Provider      string
	ClientID      string
	UserInfoURL   string
	IsOIDC        bool
	Issuer        string
	JWKSURL       string
	AutoProvision bool
	config        *oauth2.Config
}

// oauthProfile carries the claims a first sign-in may use. Only Subject is
// authoritative; the handle, display name, and address are provider hints.
type oauthProfile struct {
	Subject     string
	Handle      string
	DisplayName string
	Email       string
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
	resp, err := s.client.Do(req)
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
	// GitHub's userinfo has no OIDC `sub`: it identifies the account with a
	// numeric `id` and a `login` handle. Both shapes share one decode.
	var raw struct {
		Subject           string      `json:"sub"`
		ID                json.Number `json:"id"`
		PreferredUsername string      `json:"preferred_username"`
		Username          string      `json:"username"`
		Login             string      `json:"login"`
		Name              string      `json:"name"`
		Email             string      `json:"email"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return oauthProfile{}, apierror.Unauthenticated("oauth userinfo is invalid")
	}
	subject := firstNonEmpty(strings.TrimSpace(raw.Subject), strings.TrimSpace(raw.ID.String()))
	if subject == "" {
		return oauthProfile{}, apierror.Unauthenticated("oauth userinfo has no subject")
	}
	return oauthProfile{
		Subject:     subject,
		Handle:      firstNonEmpty(raw.PreferredUsername, raw.Username, raw.Login),
		DisplayName: raw.Name,
		Email:       raw.Email,
	}, nil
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
		EmailVerified     *bool  `json:"email_verified"`
		PreferredUsername string `json:"preferred_username"`
		Username          string `json:"username"`
		Name              string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return oauthProfile{}, apierror.Unauthenticated("id_token claims are invalid")
	}
	// An address the provider explicitly marks unverified must not be used for
	// a new account. Providers that omit the claim keep working.
	if claims.Email != "" && claims.EmailVerified != nil && !*claims.EmailVerified {
		return oauthProfile{}, apierror.Unauthenticated("id_token email is not verified")
	}
	return oauthProfile{
		Subject:     idToken.Subject,
		Handle:      firstNonEmpty(claims.PreferredUsername, claims.Username),
		DisplayName: claims.Name,
		Email:       claims.Email,
	}, nil
}

func (s *OAuthLoginService) oidcVerifier(ctx context.Context, cfg oauthConfig) (*oidc.IDTokenVerifier, error) {
	if cfg.Issuer == "" {
		return nil, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "oidc issuer is not configured")
	}
	ctx = oidc.ClientContext(ctx, s.client)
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
	if err := s.auth.checkRegistration(ctx); err != nil {
		return entity.User{}, err
	}
	// A provider-supplied address is optional and unverified; a malformed one
	// is dropped rather than failing a login the provider already accepted.
	email := strings.ToLower(strings.TrimSpace(profile.Email))
	if email != "" && !entity.ValidEmail(email) {
		email = ""
	}
	if email != "" {
		_, found, err := s.users.LookupByEmail(ctx, email)
		if err != nil {
			return entity.User{}, err
		}
		if found {
			return entity.User{}, oauthEmailTaken(email)
		}
	}
	base, suffixed := provisionUsername(profile, provider, email)
	now := s.now().UTC()
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.New()), now),
		Username: base,
		Nickname: provisionNickname(profile),
		Email:    email,
		Role:     entity.UserRoleMember,
		Status:   entity.UserStatusActive,
	}
	identity := entity.AuthIdentity{
		Base:     entity.Base[entity.AuthIdentityID]{ID: entity.AuthIdentityID(uuid.New()), CreatedAt: now},
		UserID:   user.ID,
		Provider: provider,
		Subject:  profile.Subject,
	}
	err := s.users.CreateWithIdentity(ctx, user, identity)
	if errors.Is(err, entity.ErrDuplicate) || errors.Is(err, entity.ErrConflict) {
		// The handle is the only field that can collide on a first sign-in.
		// Retry once with the deterministic suffix instead of scanning.
		user.Username = suffixed
		err = s.users.CreateWithIdentity(ctx, user, identity)
	}
	if err != nil {
		if errors.Is(err, entity.ErrDuplicate) || errors.Is(err, entity.ErrConflict) {
			if email != "" {
				return entity.User{}, oauthEmailTaken(email)
			}
			return entity.User{}, apierror.AlreadyExists("user", user.Username)
		}
		return entity.User{}, err
	}
	return user, nil
}

// oauthIdentityUnlinked tells the caller to sign in with an existing method
// and link the provider instead of silently creating a second account.
func oauthIdentityUnlinked() *apierror.Error {
	return apierror.PermissionDenied(
		reasonOAuthIdentityUnlinked,
		"this provider is not linked to an account; sign in and link it first",
	)
}

// oauthEmailTaken reports the one conflict a provider login cannot resolve by
// itself. The caller must sign in with an existing method and link this
// provider explicitly instead of the server merging two accounts by email.
func oauthEmailTaken(email string) *apierror.Error {
	return apierror.New(
		codes.AlreadyExists,
		apierror.Reason("EMAIL_ALREADY_EXISTS"),
		"an account with email "+email+" already exists; sign in and link this provider",
	)
}

// provisionUsernameMax mirrors the upper bound in entity.ValidUsername.
const provisionUsernameMax = 32

// provisionUsername derives the public handle for a first provider sign-in.
// The base comes from the provider handle, then the address local part. The
// hash suffix is deterministic in (provider, subject), so a retry after a
// unique collision converges instead of scanning for a free number.
func provisionUsername(profile oauthProfile, provider, email string) (base, suffixed string) {
	sum := sha256.Sum256([]byte(provider + "\x00" + profile.Subject))
	suffix := "-" + hex.EncodeToString(sum[:4])
	handle := strings.Trim(sanitizeUsername(firstNonEmpty(profile.Handle, emailLocal(email))), ".-")
	if handle != "" {
		base = clipUsername(handle, len(suffix))
		return base, base + suffix
	}
	// A handle nobody supplied would otherwise squat the provider name.
	base = clipUsername(strings.Trim(sanitizeUsername(provider), ".-"), len(suffix))
	return base + suffix, base + suffix
}

func clipUsername(base string, reserved int) string {
	if len(base)+reserved > provisionUsernameMax {
		base = strings.TrimRight(base[:provisionUsernameMax-reserved], ".-")
	}
	if base == "" {
		return "user"
	}
	return base
}

// provisionNickname keeps the provider's display name without letting control
// characters or an over-long claim into a user row.
func provisionNickname(profile oauthProfile) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(profile.DisplayName))
	if runes := []rune(name); len(runes) > entity.MaxNicknameRunes {
		name = string(runes[:entity.MaxNicknameRunes])
	}
	return name
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func emailLocal(email string) string {
	if at := strings.IndexByte(email, '@'); at > 0 {
		return email[:at]
	}
	return ""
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
