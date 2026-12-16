package auth

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identity "github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

type unlinkIdentities struct {
	IdentityStore
	items   []entity.AuthIdentity
	deleted []entity.AuthIdentityID
}

func (s *unlinkIdentities) ListByUser(context.Context, entity.UserID) ([]entity.AuthIdentity, error) {
	return s.items, nil
}

func (s *unlinkIdentities) Delete(_ context.Context, id entity.AuthIdentityID, _ entity.UserID) error {
	s.deleted = append(s.deleted, id)
	return nil
}

type unlinkPasskeys struct {
	PasskeyStore
	count int
}

func (s *unlinkPasskeys) ListPasskeys(context.Context, entity.UserID) ([]entity.Passkey, error) {
	return make([]entity.Passkey, s.count), nil
}

type unlinkPasswords struct {
	PasswordStore
	has bool
}

func (s *unlinkPasswords) Get(context.Context, entity.UserID) (entity.UserPassword, error) {
	if !s.has {
		return entity.UserPassword{}, entity.ErrNotFound
	}
	return entity.UserPassword{}, nil
}

func unlinkFixture(t *testing.T, identities int, hasPassword bool, passkeys int) (*OAuthLoginService, authz.Actor, *unlinkIdentities, entity.AuthIdentityID) {
	t.Helper()
	userID := entity.UserID{1}
	now := time.Now()
	actor := authz.NewActor(identity.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			Base:   entity.Base[entity.CredentialID]{ID: entity.CredentialID{1}, CreatedAt: now},
			UserID: userID,
			Kind:   entity.CredentialKindSession,
			AuthAt: now,
		},
		Role:   entity.UserRoleOwner,
		Status: entity.UserStatusActive,
	}))
	store := &unlinkIdentities{items: make([]entity.AuthIdentity, 0, identities)}
	for i := range identities {
		store.items = append(store.items, entity.AuthIdentity{
			Base:   entity.Base[entity.AuthIdentityID]{ID: entity.AuthIdentityID{byte(i + 1)}},
			UserID: userID,
		})
	}
	svc := &OAuthLoginService{
		identites: store,
		passkeys:  &unlinkPasskeys{count: passkeys},
		auth:      &AuthService{passwords: &unlinkPasswords{has: hasPassword}},
	}
	return svc, actor, store, store.items[0].ID
}

func TestUnlinkRefusesLastSignInMethod(t *testing.T) {
	svc, actor, store, id := unlinkFixture(t, 1, false, 0)

	err := svc.Unlink(context.Background(), actor, id)
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("err = %v, want FailedPrecondition", err)
	}
	if len(store.deleted) != 0 {
		t.Fatalf("deleted = %v, want none", store.deleted)
	}
}

func TestUnlinkAllowsWhenPasswordRemains(t *testing.T) {
	svc, actor, store, id := unlinkFixture(t, 1, true, 0)

	if err := svc.Unlink(context.Background(), actor, id); err != nil {
		t.Fatal(err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != id {
		t.Fatalf("deleted = %v, want %s", store.deleted, id)
	}
}

func TestUnlinkAllowsWhenPasskeyRemains(t *testing.T) {
	svc, actor, store, id := unlinkFixture(t, 1, false, 1)

	if err := svc.Unlink(context.Background(), actor, id); err != nil {
		t.Fatal(err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != id {
		t.Fatalf("deleted = %v, want %s", store.deleted, id)
	}
}

func TestUnlinkRejectsUnknownIdentity(t *testing.T) {
	svc, actor, store, _ := unlinkFixture(t, 2, true, 0)

	err := svc.Unlink(context.Background(), actor, entity.AuthIdentityID{9})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("err = %v, want NotFound", err)
	}
	if len(store.deleted) != 0 {
		t.Fatalf("deleted = %v, want none", store.deleted)
	}
}
