package auth

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/entity"
)

// UserStore is the user persistence surface auth needs.
type UserStore interface {
	Count(ctx context.Context) (int, error)
	CreateWithPassword(ctx context.Context, u entity.User, hash string, now time.Time) error
	CreateWithIdentity(ctx context.Context, u entity.User, identity entity.AuthIdentity) error
	Get(ctx context.Context, id entity.UserID) (entity.User, error)
	LookupByUsername(ctx context.Context, username string) (entity.User, bool, error)
	LookupByEmail(ctx context.Context, email string) (entity.User, bool, error)
	// HasIdentity reports whether the user can sign in through an external
	// identity provider. It keeps passkey deletion from removing the last way
	// into an OAuth-only account.
	HasIdentity(ctx context.Context, id entity.UserID) (bool, error)
}

// PasswordStore is the password persistence surface auth needs.
type PasswordStore interface {
	Get(ctx context.Context, userID entity.UserID) (entity.UserPassword, error)
	Set(ctx context.Context, userID entity.UserID, hash string, now time.Time) error
}

// CredentialStore is the credential surface auth needs.
type CredentialStore interface {
	authn.CredentialStore
	Get(ctx context.Context, id entity.CredentialID, userID entity.UserID) (entity.Credential, error)
	List(ctx context.Context, userID entity.UserID) ([]entity.Credential, error)
}

// SetupStore is the first-run setup surface.
type SetupStore interface {
	Initialized(ctx context.Context) (bool, error)
	Claim(ctx context.Context, u entity.User, passwordHash, instanceID string, now time.Time) error
}

// OAuthCode is one authorization-code grant.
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

// OAuthRefreshToken is one refresh-token grant.
type OAuthRefreshToken struct {
	TokenHash []byte
	FamilyID  string
	ClientID  string
	UserID    entity.UserID
	Scopes    []string
	Audience  string
	Status    string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// OAuthLoginState is one pending third-party login.
type OAuthLoginState struct {
	StateHash   []byte
	Provider    string
	Verifier    string
	Nonce       string
	RedirectURI string
	// LinkUserID is set when an already signed-in user is adding this provider
	// to their account instead of signing in with it.
	LinkUserID *entity.UserID
	// StepUpUserID and StepUpCredentialID bind a provider round-trip to the
	// session that asked for a freshness refresh. Both are nil for sign-in.
	StepUpUserID       *entity.UserID
	StepUpCredentialID *entity.CredentialID
	// ReturnTo is the same-origin path a step-up returns to.
	ReturnTo  string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// IdentityStore is the external identity surface.
type IdentityStore interface {
	Get(ctx context.Context, provider, subject string) (entity.AuthIdentity, error)
	ListByUser(ctx context.Context, userID entity.UserID) ([]entity.AuthIdentity, error)
	Create(ctx context.Context, identity entity.AuthIdentity) error
	Delete(ctx context.Context, id entity.AuthIdentityID, userID entity.UserID) error
}

// OAuthStateStore is the login-state surface.
type OAuthStateStore interface {
	Create(ctx context.Context, state OAuthLoginState) error
	Consume(ctx context.Context, hash []byte, now time.Time) (OAuthLoginState, error)
}

// DeviceCodeStore is the device authorization surface.
type DeviceCodeStore interface {
	Create(ctx context.Context, code entity.DeviceCode) error
	GetByDeviceHash(ctx context.Context, hash []byte) (entity.DeviceCode, error)
	GetByUserCode(ctx context.Context, code string) (entity.DeviceCode, error)
	Approve(ctx context.Context, hash []byte, userID entity.UserID, now time.Time) error
	SetLastPolledAt(ctx context.Context, hash []byte, now time.Time) error
	Expire(ctx context.Context, hash []byte, now time.Time) error
	Claim(ctx context.Context, hash []byte, now time.Time) (entity.DeviceCode, error)
}

// PasskeyStore is the WebAuthn persistence surface.
type PasskeyStore interface {
	CreatePasskey(ctx context.Context, p entity.Passkey) error
	ListPasskeys(ctx context.Context, userID entity.UserID) ([]entity.Passkey, error)
	UpdatePasskey(ctx context.Context, p entity.Passkey) error
	MarkPasskeyCompromised(ctx context.Context, id entity.PasskeyID, now time.Time) error
	RenamePasskey(ctx context.Context, id entity.PasskeyID, userID entity.UserID, name string) error
	DeletePasskey(ctx context.Context, id entity.PasskeyID, userID entity.UserID) error
	CreateCeremony(ctx context.Context, c entity.WebAuthnCeremony) error
	ConsumeCeremony(ctx context.Context, id string, now time.Time) (entity.WebAuthnCeremony, error)
}

// OAuthCodeStore is the authorization-code surface.
type OAuthCodeStore interface {
	Create(ctx context.Context, code OAuthCode) error
	Lookup(ctx context.Context, hash []byte, now time.Time) (OAuthCode, error)
	Consume(ctx context.Context, hash []byte, now time.Time) (OAuthCode, error)
}

// OAuthRefreshStore is the refresh-token surface.
type OAuthRefreshStore interface {
	Create(ctx context.Context, token OAuthRefreshToken) error
	Rotate(ctx context.Context, oldHash []byte, now time.Time, next OAuthRefreshToken) (OAuthRefreshToken, error)
	RevokeFamily(ctx context.Context, familyID string, now time.Time) error
	Lookup(ctx context.Context, hash []byte) (OAuthRefreshToken, error)
	RevokeByClient(ctx context.Context, userID entity.UserID, clientID string, now time.Time) error
}
