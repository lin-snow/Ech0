package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
)

func TestAuthIdentityContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)
	now := time.Now().UTC()

	identity := repository.NewAuthIdentity(user.ID, "oidc", "subject-1", now)
	if err := store.AuthIdentities.Create(ctx, identity); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := store.AuthIdentities.Get(ctx, "oidc", "subject-1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != identity.ID || got.UserID != user.ID {
		t.Fatalf("identity = %+v, want %+v", got, identity)
	}
	if got.CreatedAt.UnixMilli() != now.UnixMilli() {
		t.Fatalf("created_at = %d, want %d", got.CreatedAt.UnixMilli(), now.UnixMilli())
	}

	if _, err := store.AuthIdentities.Get(ctx, "oidc", "missing"); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Get missing = %v, want entity.ErrNotFound", err)
	}

	duplicate := repository.NewAuthIdentity(user.ID, "oidc", "subject-1", now)
	if err := store.AuthIdentities.Create(ctx, duplicate); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("duplicate Create = %v, want entity.ErrDuplicate", err)
	}
}
