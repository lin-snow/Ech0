package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/auth"
)

func TestOAuthStateContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	hash := []byte("state-1")

	state := auth.OAuthLoginState{
		StateHash:   hash,
		Provider:    "oidc",
		Verifier:    "verifier",
		Nonce:       "nonce",
		RedirectURI: "https://example.com/callback",
		ExpiresAt:   now.Add(time.Minute),
		CreatedAt:   now,
	}
	if err := store.OAuthStates.Create(ctx, state); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := store.OAuthStates.Create(ctx, state); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("duplicate Create = %v, want entity.ErrDuplicate", err)
	}

	got, err := store.OAuthStates.Consume(ctx, hash, now)
	if err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if got.Verifier != "verifier" || got.Nonce != "nonce" || got.RedirectURI != state.RedirectURI {
		t.Fatalf("state = %+v", got)
	}

	// State is single-use.
	if _, err := store.OAuthStates.Consume(ctx, hash, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("second Consume = %v, want entity.ErrNotFound", err)
	}

	expiredHash := []byte("state-2")
	if err := store.OAuthStates.Create(ctx, auth.OAuthLoginState{
		StateHash: expiredHash,
		Provider:  "oidc",
		Verifier:  "v",
		ExpiresAt: now.Add(-time.Second),
		CreatedAt: now.Add(-time.Minute),
	}); err != nil {
		t.Fatalf("Create expired: %v", err)
	}
	if _, err := store.OAuthStates.Consume(ctx, expiredHash, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Consume expired = %v, want entity.ErrNotFound", err)
	}
}
