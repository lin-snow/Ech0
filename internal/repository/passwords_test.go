package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

func TestPasswordContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)

	if _, err := store.Passwords.Get(ctx, user.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Get missing = %v, want entity.ErrNotFound", err)
	}

	now := time.Now().UTC()
	if err := store.Passwords.Set(ctx, user.ID, "hash-1", now); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := store.Passwords.Get(ctx, user.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Hash != "hash-1" {
		t.Fatalf("hash = %q, want hash-1", got.Hash)
	}
	if got.UpdatedAt.UnixMilli() != now.UnixMilli() {
		t.Fatalf("updated_at = %d, want %d", got.UpdatedAt.UnixMilli(), now.UnixMilli())
	}

	later := now.Add(time.Second)
	if err := store.Passwords.Set(ctx, user.ID, "hash-2", later); err != nil {
		t.Fatalf("Set upsert: %v", err)
	}
	got, err = store.Passwords.Get(ctx, user.ID)
	if err != nil {
		t.Fatalf("Get after upsert: %v", err)
	}
	if got.Hash != "hash-2" || got.UpdatedAt.UnixMilli() != later.UnixMilli() {
		t.Fatalf("upsert = %+v", got)
	}

	if err := store.Passwords.Delete(ctx, user.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Passwords.Get(ctx, user.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Get after delete = %v, want entity.ErrNotFound", err)
	}
	// Deleting an absent password is a no-op, not a not-found.
	if err := store.Passwords.Delete(ctx, user.ID); err != nil {
		t.Fatalf("repeated Delete = %v", err)
	}
}
