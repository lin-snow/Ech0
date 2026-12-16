package auth

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/setting"
)

// Session is the authenticated view returned to the browser. The secret is
// carried only by the Set-Cookie header or the CreateToken response.
type Session struct {
	User         entity.User
	Kind         entity.CredentialKind
	CredentialID entity.CredentialID
	Scopes       []string
	Audience     string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	// AuthenticatedAt is the last proof of the subject; freshness-gated
	// actions are allowed for MaxAuthAge after it.
	AuthenticatedAt time.Time
}

type AuthResult struct {
	Session Session
	Secret  string
}

type RegisterInput struct {
	Username string
	Password string
	Email    string
	Locale   string
	Timezone string
}

// AuthOptions carries instance-level account policy. The zero value keeps
// registration open and unlimited.
type AuthOptions struct {
	MaxUsers int
}

type TokenInput struct {
	Name          string
	Scopes        []string
	Audience      string
	ExpiresInDays int32
}

// Settings is the consumer-side settings surface auth needs: the desired
// snapshot for policy reads, and typed patches for the first-run site values.
type Settings interface {
	Snapshot() *setting.Snapshot
	Update(ctx context.Context, key string, params setting.Patch) (setting.GroupView, error)
}

// AuthService owns password login, browser sessions, and API tokens. Every
// method that yields a credential ends at one issuer.
type AuthService struct {
	users     UserStore
	passwords PasswordStore
	creds     CredentialStore
	setup     SetupStore
	issuer    *authn.Issuer
	settings  Settings
	bus       *eventbus.Bus
	maxUsers  int
	now       func() time.Time
}

func NewAuthService(
	settings Settings,
	users UserStore,
	passwords PasswordStore,
	creds CredentialStore,
	setup SetupStore,
	bus *eventbus.Bus,
	opts AuthOptions,
) *AuthService {
	if users == nil || passwords == nil || creds == nil || setup == nil || bus == nil {
		panic("service: nil auth dependency")
	}
	return &AuthService{
		users:     users,
		passwords: passwords,
		creds:     creds,
		setup:     setup,
		issuer:    authn.NewIssuer(creds),
		settings:  settings,
		bus:       bus,
		maxUsers:  opts.MaxUsers,
		now:       time.Now,
	}
}

func (s *AuthService) nowOr() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// checkRegistration applies the instance-wide admission policy shared by
// password registration and OAuth provisioning: the instance must be claimed,
// registration must be open, and the account ceiling must have room.
func (s *AuthService) checkRegistration(ctx context.Context) error {
	initialized, err := s.SetupStatus(ctx)
	if err != nil {
		return err
	}
	if !initialized {
		return setupRequired()
	}
	count, err := s.users.Count(ctx)
	if err != nil {
		return apierror.Internal(err)
	}
	if s.settings != nil {
		system, _ := setting.Value[setting.System](s.settings.Snapshot(), setting.KeySystem)
		if !system.AllowRegister {
			return apierror.PermissionDenied(apierror.ReasonPermissionDenied, "registration is closed")
		}
	}
	if s.maxUsers > 0 && count >= s.maxUsers {
		return apierror.PermissionDenied(apierror.ReasonQuotaExceeded, "user limit reached")
	}
	return nil
}

func (s *AuthService) Register(ctx context.Context, in RegisterInput) (AuthResult, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Locale = strings.TrimSpace(in.Locale)
	in.Timezone = strings.TrimSpace(in.Timezone)
	if !entity.ValidUsername(in.Username) {
		return AuthResult{}, apierror.InvalidField("username", "must be 1-32 ASCII letters, digits, '_', '.', or '-'")
	}
	if err := validatePassword(in.Password); err != nil {
		return AuthResult{}, err
	}
	if !entity.ValidEmail(in.Email) {
		return AuthResult{}, apierror.InvalidField("email", "must be a bare address")
	}
	if in.Locale != "" && !setting.IsSupportedLocale(in.Locale) {
		return AuthResult{}, apierror.InvalidField("locale", "must be a supported locale")
	}
	if !entity.ValidTimezone(in.Timezone) {
		return AuthResult{}, apierror.InvalidField("timezone", "must be an IANA name")
	}
	if err := s.checkRegistration(ctx); err != nil {
		return AuthResult{}, err
	}
	now := s.nowOr()
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.New()), now),
		Username: in.Username,
		Email:    in.Email,
		Role:     entity.UserRoleMember,
		Status:   entity.UserStatusActive,
		Locale:   in.Locale,
		Timezone: in.Timezone,
	}
	hash, err := authn.HashPassword(in.Password)
	if err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	if err := s.users.CreateWithPassword(ctx, user, hash, now); err != nil {
		if errors.Is(err, entity.ErrDuplicate) || errors.Is(err, entity.ErrConflict) {
			return AuthResult{}, apierror.AlreadyExists("user", in.Username)
		}
		return AuthResult{}, apierror.Internal(err)
	}
	s.bus.Notify(ctx, event.UserCreated{User: user})
	secret, credential, err := s.issuer.IssueSession(ctx, user.ID)
	if err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	return AuthResult{Session: s.session(user, credential), Secret: secret}, nil
}

func (s *AuthService) Login(ctx context.Context, username, password string) (AuthResult, error) {
	user, found, err := s.users.LookupByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	if !found {
		authn.DummyVerify(password)
		return AuthResult{}, apierror.Unauthenticated("invalid username or password")
	}
	stored, err := s.passwords.Get(ctx, user.ID)
	if err != nil {
		if !errors.Is(err, entity.ErrNotFound) {
			return AuthResult{}, apierror.Internal(err)
		}
		authn.DummyVerify(password)
		return AuthResult{}, apierror.Unauthenticated("invalid username or password")
	}
	if err := authn.VerifyPassword(stored.Hash, password); err != nil {
		return AuthResult{}, apierror.Unauthenticated("invalid username or password")
	}
	if user.Status != entity.UserStatusActive {
		return AuthResult{}, apierror.PermissionDenied(apierror.ReasonPermissionDenied, "account is disabled")
	}
	secret, credential, err := s.issuer.IssueSession(ctx, user.ID)
	if err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	return AuthResult{Session: s.session(user, credential), Secret: secret}, nil
}

func (s *AuthService) Logout(ctx context.Context, actor authz.Actor) error {
	if err := authz.Authorize(actor, authz.SessionRevoke, authz.Resource{}); err != nil {
		return err
	}
	if actor.CredentialID() == (entity.CredentialID{}) {
		return nil
	}
	if err := s.issuer.Revoke(ctx, actor.CredentialID(), actor.UserID()); err != nil && !errors.Is(err, entity.ErrNotFound) {
		return apierror.Internal(err)
	}
	return nil
}

func (s *AuthService) Session(ctx context.Context, actor authz.Actor) (Session, error) {
	if err := authz.Authorize(actor, authz.SessionRead, authz.Resource{}); err != nil {
		return Session{}, err
	}
	user, err := s.users.Get(ctx, actor.UserID())
	if err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return Session{}, apierror.Unauthenticated("session is no longer valid")
		}
		return Session{}, apierror.Internal(err)
	}
	credential, err := s.creds.Get(ctx, actor.CredentialID(), actor.UserID())
	if err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return Session{}, apierror.Unauthenticated("session is no longer valid")
		}
		return Session{}, apierror.Internal(err)
	}
	session := s.session(user, credential)
	session.Kind = actor.Kind()
	session.Scopes = actor.ScopeStrings()
	return session, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, actor authz.Actor, current, next string) (AuthResult, error) {
	if err := authz.Authorize(actor, authz.CredentialCreate, authz.Resource{}); err != nil {
		return AuthResult{}, err
	}
	if err := validatePassword(next); err != nil {
		return AuthResult{}, err
	}
	stored, err := s.passwords.Get(ctx, actor.UserID())
	if err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return AuthResult{}, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "password login is not configured")
		}
		return AuthResult{}, apierror.Internal(err)
	}
	if err := authn.VerifyPassword(stored.Hash, current); err != nil {
		return AuthResult{}, apierror.Unauthenticated("current password is incorrect")
	}
	hash, err := authn.HashPassword(next)
	if err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	now := s.nowOr()
	if err := s.passwords.Set(ctx, actor.UserID(), hash, now); err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	if err := s.issuer.RevokeAll(ctx, actor.UserID(), entity.CredentialID{}); err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	secret, credential, err := s.issuer.IssueSession(ctx, actor.UserID())
	if err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	user, err := s.users.Get(ctx, actor.UserID())
	if err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	return AuthResult{Session: s.session(user, credential), Secret: secret}, nil
}

// Reauth refreshes the caller's freshness window without issuing a new
// session. It is the only way auth_at moves after login, so the 30-day session
// lifetime is unaffected by a step-up.
func (s *AuthService) Reauth(ctx context.Context, actor authz.Actor, password string) (Session, error) {
	if err := authz.Authorize(actor, authz.SessionReauth, authz.Resource{}); err != nil {
		return Session{}, err
	}
	stored, err := s.passwords.Get(ctx, actor.UserID())
	if err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return Session{}, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "password login is not configured")
		}
		return Session{}, apierror.Internal(err)
	}
	if err := authn.VerifyPassword(stored.Hash, password); err != nil {
		return Session{}, apierror.Unauthenticated("password is incorrect")
	}
	return s.RefreshCredentialFreshness(ctx, actor.UserID(), actor.CredentialID())
}

// RefreshFreshness moves the caller's freshness window after a step-up that
// already proved the subject, such as a passkey assertion. It never issues a
// new session or moves the session expiry.
func (s *AuthService) RefreshFreshness(ctx context.Context, actor authz.Actor) (Session, error) {
	if err := authz.Authorize(actor, authz.SessionReauth, authz.Resource{}); err != nil {
		return Session{}, err
	}
	return s.RefreshCredentialFreshness(ctx, actor.UserID(), actor.CredentialID())
}

// RefreshCredentialFreshness is the step-up path for a flow that established
// the subject before reaching this method, such as an OAuth callback whose
// state was bound to the acting credential. The caller owns that binding.
func (s *AuthService) RefreshCredentialFreshness(
	ctx context.Context,
	userID entity.UserID,
	credentialID entity.CredentialID,
) (Session, error) {
	credential, err := s.creds.Get(ctx, credentialID, userID)
	if err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return Session{}, apierror.Unauthenticated("session is no longer valid")
		}
		return Session{}, apierror.Internal(err)
	}
	now := s.nowOr()
	if credential.Kind != entity.CredentialKindSession || credential.RevokedAt != nil ||
		!credential.ExpiresAt.After(now) {
		return Session{}, apierror.Unauthenticated("session is no longer valid")
	}
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return Session{}, apierror.Internal(err)
	}
	if user.Status != entity.UserStatusActive {
		return Session{}, apierror.Unauthenticated("account is disabled")
	}
	if err := s.creds.SetAuthAt(ctx, credentialID, userID, now); err != nil {
		return Session{}, apierror.Internal(err)
	}
	credential.AuthAt = now
	return s.session(user, credential), nil
}

func (s *AuthService) ListCredentials(ctx context.Context, actor authz.Actor) ([]entity.Credential, error) {
	if err := authz.Authorize(actor, authz.CredentialList, authz.Resource{}); err != nil {
		return nil, err
	}
	items, err := s.creds.List(ctx, actor.UserID())
	if err != nil {
		return nil, apierror.Internal(err)
	}
	return items, nil
}

func (s *AuthService) CreateToken(ctx context.Context, actor authz.Actor, in TokenInput) (string, entity.Credential, error) {
	if err := authz.Authorize(actor, authz.CredentialCreate, authz.Resource{}); err != nil {
		return "", entity.Credential{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return "", entity.Credential{}, apierror.InvalidField("name", "must not be empty")
	}
	if len(in.Name) > 100 {
		return "", entity.Credential{}, apierror.InvalidField("name", "must be at most 100 characters")
	}
	if len(in.Scopes) == 0 {
		return "", entity.Credential{}, apierror.InvalidField("scopes", "must not be empty")
	}
	set := authz.ScopeSet{}
	for _, value := range in.Scopes {
		scope := authz.Scope(value)
		if !authz.ValidScope(scope) {
			return "", entity.Credential{}, apierror.InvalidField("scopes", "unknown scope "+value)
		}
		if !actor.HasScope(scope) {
			return "", entity.Credential{}, apierror.PermissionDenied(apierror.ReasonPermissionDenied, "scope not granted to this account")
		}
		set.Add(scope)
	}
	scopes := set.List()
	days := in.ExpiresInDays
	if days == 0 {
		days = 30
	}
	if days < 1 || days > 365 {
		return "", entity.Credential{}, apierror.InvalidField("expires_in_days", "must be between 1 and 365")
	}
	secret, credential, err := s.issuer.IssueToken(ctx, actor.UserID(), in.Name, "", scopes, in.Audience, time.Duration(days)*24*time.Hour)
	if err != nil {
		return "", entity.Credential{}, apierror.Internal(err)
	}
	return secret, credential, nil
}

func (s *AuthService) RevokeCredential(ctx context.Context, actor authz.Actor, id entity.CredentialID) error {
	if err := authz.Authorize(actor, authz.CredentialRevoke, authz.Resource{}); err != nil {
		return err
	}
	if err := s.issuer.Revoke(ctx, id, actor.UserID()); err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return apierror.NotFound("credential", id.String())
		}
		return apierror.Internal(err)
	}
	return nil
}

// RevokeOtherSessions signs out every browser session except the caller's.
// API tokens stay valid; those are revoked explicitly by id or by a password
// change.
func (s *AuthService) RevokeOtherSessions(ctx context.Context, actor authz.Actor) error {
	if err := authz.Authorize(actor, authz.CredentialRevokeOthers, authz.Resource{}); err != nil {
		return err
	}
	if actor.CredentialID() == (entity.CredentialID{}) {
		return nil
	}
	if err := s.issuer.RevokeSessions(ctx, actor.UserID(), actor.CredentialID()); err != nil {
		return apierror.Internal(err)
	}
	return nil
}

func (s *AuthService) session(user entity.User, credential entity.Credential) Session {
	return Session{
		User:            user,
		Kind:            entity.CredentialKindSession,
		CredentialID:    credential.ID,
		Scopes:          authz.ScopesForRole(string(user.Role)).List(),
		Audience:        credential.Audience,
		CreatedAt:       credential.CreatedAt,
		ExpiresAt:       credential.ExpiresAt,
		AuthenticatedAt: credential.AuthAt,
	}
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return apierror.InvalidField("password", "must be at least 8 characters")
	}
	if len(password) > 256 {
		return apierror.InvalidField("password", "must be at most 256 characters")
	}
	return nil
}

// IssueSession is the single entry point for every authentication method after
// it has established a user identity (password, passkey, OIDC, device).
func (s *AuthService) IssueSession(ctx context.Context, userID entity.UserID) (AuthResult, error) {
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return AuthResult{}, err
	}
	if user.Status != entity.UserStatusActive {
		return AuthResult{}, apierror.Unauthenticated("account is disabled")
	}
	secret, credential, err := s.issuer.IssueSession(ctx, user.ID)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{Session: s.session(user, credential), Secret: secret}, nil
}

// IssueTokenForUser is used by the device grant and MCP OAuth after the user
// has approved the client. Scopes must be a subset of the user's role scopes.
func (s *AuthService) IssueTokenForUser(
	ctx context.Context,
	userID entity.UserID,
	name string,
	clientID string,
	scopes []string,
	audience string,
	ttl time.Duration,
) (string, entity.Credential, error) {
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return "", entity.Credential{}, err
	}
	if user.Status != entity.UserStatusActive {
		return "", entity.Credential{}, apierror.Unauthenticated("account is disabled")
	}
	granted, err := s.credentialScopes(user, scopes)
	if err != nil {
		return "", entity.Credential{}, err
	}
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}
	if name == "" {
		name = "device token"
	}
	return s.issuer.IssueToken(ctx, user.ID, name, clientID, granted, audience, ttl)
}

// HasPassword reports whether the account still has a password sign-in. It
// lets passkey management refuse to remove the last way into an account.
func (s *AuthService) HasPassword(ctx context.Context, userID entity.UserID) (bool, error) {
	if _, err := s.passwords.Get(ctx, userID); err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return false, nil
		}
		return false, apierror.Internal(err)
	}
	return true, nil
}

// LookupToken resolves an API token from its plaintext, without a user scope.
// It backs the RFC 7009 revocation endpoint, where possession is the proof.
func (s *AuthService) LookupToken(ctx context.Context, secret string) (entity.CredentialRecord, bool, error) {
	return s.creds.Lookup(ctx, authn.HashSecret(secret), entity.CredentialKindToken, s.now().UTC())
}

// RevokeRecord revokes one credential that was already resolved by secret.
func (s *AuthService) RevokeRecord(ctx context.Context, record entity.CredentialRecord) error {
	if err := s.issuer.Revoke(ctx, record.ID, record.UserID); err != nil {
		if errors.Is(err, entity.ErrNotFound) {
			return nil
		}
		return apierror.Internal(err)
	}
	return nil
}

// RevokeClientTokens disconnects one OAuth client from an account.
func (s *AuthService) RevokeClientTokens(ctx context.Context, userID entity.UserID, clientID string) error {
	if clientID == "" {
		return nil
	}
	if err := s.creds.RevokeByClient(ctx, userID, clientID, s.now().UTC()); err != nil {
		return apierror.Internal(err)
	}
	return nil
}

func (s *AuthService) credentialScopes(user entity.User, values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, apierror.InvalidField("scopes", "must not be empty")
	}
	role := authz.ScopesForRole(string(user.Role))
	out := authz.ScopeSet{}
	for _, value := range values {
		scope := authz.Scope(value)
		if !authz.ValidScope(scope) {
			return nil, apierror.InvalidField("scopes", "unknown scope "+value)
		}
		if !role.Has(scope) {
			return nil, apierror.PermissionDenied(apierror.ReasonPermissionDenied, "scope not granted to this account")
		}
		out.Add(scope)
	}
	return out.List(), nil
}
