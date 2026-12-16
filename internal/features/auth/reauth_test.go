package auth

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identity "github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
)

// The stubs embed the full store interfaces; only the methods Reauth reaches
// are implemented, so an accidental new call panics instead of passing.
type reauthUsers struct {
	UserStore
	user entity.User
}

func (s *reauthUsers) Get(context.Context, entity.UserID) (entity.User, error) { return s.user, nil }

type reauthPasswords struct {
	PasswordStore
	hash string
}

func (s *reauthPasswords) Get(_ context.Context, userID entity.UserID) (entity.UserPassword, error) {
	return entity.UserPassword{UserID: userID, Hash: s.hash}, nil
}

type reauthCreds struct {
	authn.CredentialStore
	cred   entity.Credential
	authAt time.Time
}

func (c *reauthCreds) Get(context.Context, entity.CredentialID, entity.UserID) (entity.Credential, error) {
	return c.cred, nil
}

func (c *reauthCreds) List(context.Context, entity.UserID) ([]entity.Credential, error) {
	return nil, nil
}

func (c *reauthCreds) SetAuthAt(_ context.Context, _ entity.CredentialID, _ entity.UserID, now time.Time) error {
	c.authAt = now
	return nil
}

type reauthSetup struct{ SetupStore }

func TestReauthRefreshesFreshnessWithoutMovingExpiry(t *testing.T) {
	now := time.Now()
	hash, err := authn.HashPassword("correct horse")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID{1}, now),
		Username: "owner",
		Role:     entity.UserRoleOwner,
		Status:   entity.UserStatusActive,
	}
	cred := entity.Credential{
		Base:      entity.Base[entity.CredentialID]{ID: entity.CredentialID{1}, CreatedAt: now.Add(-time.Hour)},
		UserID:    user.ID,
		Kind:      entity.CredentialKindSession,
		ExpiresAt: now.Add(24 * time.Hour),
		AuthAt:    now.Add(-time.Hour),
	}
	creds := &reauthCreds{cred: cred}
	service := NewAuthService(
		nil,
		&reauthUsers{user: user},
		&reauthPasswords{hash: hash},
		creds,
		&reauthSetup{},
		eventbus.New(eventbus.Options{}),
		AuthOptions{},
	)
	service.now = func() time.Time { return now }
	actor := authz.NewActor(identity.IdentityFromCredential(entity.CredentialRecord{
		Credential: cred,
		Role:       user.Role,
		Status:     user.Status,
	}))

	session, err := service.Reauth(context.Background(), actor, "correct horse")
	if err != nil {
		t.Fatalf("Reauth: %v", err)
	}
	if !creds.authAt.Equal(now) {
		t.Fatalf("auth_at = %v, want %v", creds.authAt, now)
	}
	if !session.AuthenticatedAt.Equal(now) {
		t.Fatalf("session authenticatedAt = %v, want %v", session.AuthenticatedAt, now)
	}
	if !session.ExpiresAt.Equal(cred.ExpiresAt) {
		t.Fatalf("session expiry moved: %v, want %v", session.ExpiresAt, cred.ExpiresAt)
	}

	if _, err := service.Reauth(context.Background(), actor, "wrong horse"); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("wrong password = %v, want Unauthenticated", err)
	}
	if !creds.authAt.Equal(now) {
		t.Fatalf("failed step-up moved auth_at to %v", creds.authAt)
	}
}
