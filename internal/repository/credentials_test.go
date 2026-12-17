package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

func newCredential(user entity.User, hash []byte, kind entity.CredentialKind, expires time.Time) entity.Credential {
	now := time.Now().UTC()
	return entity.Credential{
		Base:       entity.Base[entity.CredentialID]{ID: entity.CredentialID(uuid.NewV7()), CreatedAt: now},
		UserID:     user.ID,
		Kind:       kind,
		SecretHash: hash,
		Name:       "web",
		Scopes:     []string{"echo:read"},
		Audience:   "web",
		ExpiresAt:  expires,
		AuthAt:     now,
		UpdatedAt:  now,
	}
}

func TestCredentialContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)
	other := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), time.Now().UTC()),
		Username: "other",
		Role:     entity.UserRoleMember,
		Status:   entity.UserStatusActive,
	}
	if err := store.Users.Create(ctx, other); err != nil {
		t.Fatalf("create other: %v", err)
	}

	now := time.Now().UTC()
	cred := newCredential(user, []byte("hash-1"), entity.CredentialKindSession, now.Add(time.Hour))
	if err := store.Credentials.Create(ctx, cred); err != nil {
		t.Fatalf("Insert: %v", err)
	}

	record, found, err := store.Credentials.Lookup(ctx, cred.SecretHash, entity.CredentialKindSession, now)
	if err != nil || !found {
		t.Fatalf("Lookup = %+v, %v, %v", record, found, err)
	}
	if record.UserID != user.ID || record.Role != entity.UserRoleMember || record.Status != entity.UserStatusActive {
		t.Fatalf("record = %+v", record)
	}
	// The kind is part of the lookup key.
	if _, found, err := store.Credentials.Lookup(ctx, cred.SecretHash, entity.CredentialKindToken, now); err != nil || found {
		t.Fatalf("Lookup wrong kind = found %v, %v", found, err)
	}
	if _, err := store.Credentials.Resolve(ctx, []byte("missing"), entity.CredentialKindSession, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Resolve missing = %v, want entity.ErrNotFound", err)
	}

	if _, err := store.Credentials.Get(ctx, cred.ID, other.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Get other user = %v, want entity.ErrNotFound", err)
	}
	got, err := store.Credentials.Get(ctx, cred.ID, user.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "web" || len(got.Scopes) != 1 {
		t.Fatalf("credential = %+v", got)
	}

	if err := store.Credentials.SetLastUsedAt(ctx, cred.ID, now); err != nil {
		t.Fatalf("TouchLastUsed: %v", err)
	}
	got, err = store.Credentials.Get(ctx, cred.ID, user.ID)
	if err != nil {
		t.Fatalf("Get after touch: %v", err)
	}
	if got.LastUsedAt == nil || got.LastUsedAt.UnixMilli() != now.UnixMilli() {
		t.Fatalf("last_used_at = %v, want %v", got.LastUsedAt, now)
	}

	steppedUp := now.Add(time.Minute)
	if err := store.Credentials.SetAuthAt(ctx, cred.ID, user.ID, steppedUp); err != nil {
		t.Fatalf("SetAuthAt: %v", err)
	}
	got, err = store.Credentials.Get(ctx, cred.ID, user.ID)
	if err != nil {
		t.Fatalf("Get after step-up: %v", err)
	}
	if got.AuthAt.UnixMilli() != steppedUp.UnixMilli() {
		t.Fatalf("auth_at = %v, want %v", got.AuthAt, steppedUp)
	}
	if got.ExpiresAt.UnixMilli() != cred.ExpiresAt.UnixMilli() {
		t.Fatalf("expires_at moved: %v, want %v", got.ExpiresAt, cred.ExpiresAt)
	}

	if err := store.Credentials.Revoke(ctx, cred.ID, user.ID, now); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if err := store.Credentials.Revoke(ctx, cred.ID, user.ID, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("repeated Revoke = %v, want entity.ErrNotFound", err)
	}
	if _, err := store.Credentials.Resolve(ctx, cred.SecretHash, entity.CredentialKindSession, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Resolve revoked = %v, want entity.ErrNotFound", err)
	}
	list, err := store.Credentials.List(ctx, user.ID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("List after revoke = %+v", list)
	}

	expired := newCredential(user, []byte("hash-expired"), entity.CredentialKindToken, now.Add(-time.Second))
	if err := store.Credentials.Create(ctx, expired); err != nil {
		t.Fatalf("Insert expired: %v", err)
	}
	if _, err := store.Credentials.Resolve(ctx, expired.SecretHash, entity.CredentialKindToken, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Resolve expired = %v, want entity.ErrNotFound", err)
	}
	if err := store.Credentials.DeleteExpired(ctx, now); err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if _, err := store.Credentials.Get(ctx, expired.ID, user.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Get expired after prune = %v, want entity.ErrNotFound", err)
	}
}
