package service

import (
	"context"
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/setting"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)

// Session is the authenticated view returned to the browser. The secret is
// carried only by the Set-Cookie header or the CreateToken response.
type Session struct {
	User         entity.User
	Kind         authn.Kind
	CredentialID entity.CredentialID
	Scopes       []string
	Audience     string
	CreatedAt    time.Time
	ExpiresAt    time.Time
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

// AuthService owns password login, browser sessions, and API tokens. Every
// method that yields a credential ends at one issuer.
type AuthService struct {
	users     *repository.Users
	passwords *repository.Passwords
	creds     *repository.Credentials
	issuer    *authn.Issuer
	settings  *SettingService
	bus       *eventbus.Bus
	maxUsers  int
	now       func() time.Time
}

func NewAuthService(
	settings *SettingService,
	users *repository.Users,
	passwords *repository.Passwords,
	creds *repository.Credentials,
	bus *eventbus.Bus,
	opts AuthOptions,
) *AuthService {
	if users == nil || passwords == nil || creds == nil || bus == nil {
		panic("service: nil auth dependency")
	}
	return &AuthService{
		users:     users,
		passwords: passwords,
		creds:     creds,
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

func (s *AuthService) Register(ctx context.Context, in RegisterInput) (AuthResult, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if !usernamePattern.MatchString(in.Username) {
		return AuthResult{}, apierror.InvalidField("username", "must be 1-32 ASCII letters, digits, '_', '.', or '-'")
	}
	if err := validatePassword(in.Password); err != nil {
		return AuthResult{}, err
	}
	if err := validateEmail(in.Email); err != nil {
		return AuthResult{}, err
	}
	if err := validateTimezone(in.Timezone); err != nil {
		return AuthResult{}, err
	}
	count, err := s.users.Count(ctx)
	if err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	if s.settings != nil {
		system, _ := setting.Value[setting.System](s.settings.Snapshot(), setting.KeySystem)
		if count > 0 && !system.AllowRegister {
			return AuthResult{}, apierror.PermissionDenied(apierror.ReasonPermissionDenied, "registration is closed")
		}
	}
	if s.maxUsers > 0 && count >= s.maxUsers {
		return AuthResult{}, apierror.PermissionDenied(apierror.ReasonQuotaExceeded, "user limit reached")
	}
	role := entity.UserRoleMember
	if count == 0 {
		role = entity.UserRoleOwner
	}
	now := s.nowOr()
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.New()), now),
		Username: in.Username,
		Email:    in.Email,
		Role:     role,
		Status:   entity.UserStatusActive,
		Locale:   in.Locale,
		Timezone: in.Timezone,
	}
	hash, err := authn.HashPassword(in.Password)
	if err != nil {
		return AuthResult{}, apierror.Internal(err)
	}
	if err := s.users.CreateWithPassword(ctx, user, hash, now); err != nil {
		if errors.Is(err, repository.ErrConflict) {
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
	user, err := s.users.GetByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return AuthResult{}, apierror.Internal(err)
		}
		authn.DummyVerify(password)
		return AuthResult{}, apierror.Unauthenticated("invalid username or password")
	}
	stored, err := s.passwords.Get(ctx, user.ID)
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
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
	if err := s.issuer.Revoke(ctx, actor.CredentialID(), actor.UserID()); err != nil && !errors.Is(err, repository.ErrNotFound) {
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
		if errors.Is(err, repository.ErrNotFound) {
			return Session{}, apierror.Unauthenticated("session is no longer valid")
		}
		return Session{}, apierror.Internal(err)
	}
	credential, err := s.creds.Get(ctx, actor.CredentialID(), actor.UserID())
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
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
		if errors.Is(err, repository.ErrNotFound) {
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
	scopes := make([]string, 0, len(in.Scopes))
	for _, value := range in.Scopes {
		scope := authz.Scope(value)
		if !authz.ValidScope(scope) {
			return "", entity.Credential{}, apierror.InvalidField("scopes", "unknown scope "+value)
		}
		if !actor.HasScope(scope) {
			return "", entity.Credential{}, apierror.PermissionDenied(apierror.ReasonPermissionDenied, "scope not granted to this account")
		}
		scopes = append(scopes, string(scope))
	}
	days := in.ExpiresInDays
	if days == 0 {
		days = 30
	}
	if days < 1 || days > 365 {
		return "", entity.Credential{}, apierror.InvalidField("expires_in_days", "must be between 1 and 365")
	}
	secret, credential, err := s.issuer.IssueToken(ctx, actor.UserID(), in.Name, scopes, in.Audience, time.Duration(days)*24*time.Hour)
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
		if errors.Is(err, repository.ErrNotFound) {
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
		User:         user,
		Kind:         authn.KindSession,
		CredentialID: credential.ID,
		Scopes:       authz.ScopesForRole(string(user.Role)).List(),
		Audience:     credential.Audience,
		CreatedAt:    credential.CreatedAt,
		ExpiresAt:    credential.ExpiresAt,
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

func validateEmail(email string) error {
	if email == "" {
		return nil
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || addr.Name != "" {
		return apierror.InvalidField("email", "must be a bare address")
	}
	return nil
}

func validateTimezone(timezone string) error {
	if timezone == "" {
		return nil
	}
	if _, err := time.LoadLocation(timezone); err != nil {
		return apierror.InvalidField("timezone", "must be an IANA name")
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
	return s.issuer.IssueToken(ctx, user.ID, name, granted, audience, ttl)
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
