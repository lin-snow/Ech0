package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/auth"
)

func TestOAuthCodeContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)
	now := time.Now().UTC()
	hash := []byte("code-1")

	code := auth.OAuthCode{
		CodeHash:      hash,
		ClientID:      "client",
		UserID:        user.ID,
		RedirectURI:   "https://example.com/callback",
		Scopes:        []string{"echo:read", "echo:write"},
		Audience:      "mcp",
		CodeChallenge: "challenge",
		ExpiresAt:     now.Add(time.Minute),
		CreatedAt:     now,
	}
	if err := store.OAuthCodes.Create(ctx, code); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Lookup must not spend the code: a bad PKCE verifier cannot burn it.
	for range 2 {
		got, err := store.OAuthCodes.Lookup(ctx, hash, now)
		if err != nil {
			t.Fatalf("Lookup: %v", err)
		}
		if got.ClientID != "client" || len(got.Scopes) != 2 || got.Scopes[1] != "echo:write" {
			t.Fatalf("code = %+v", got)
		}
	}

	consumed, err := store.OAuthCodes.Consume(ctx, hash, now)
	if err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if consumed.UserID != user.ID {
		t.Fatalf("user = %v, want %v", consumed.UserID, user.ID)
	}
	if _, err := store.OAuthCodes.Consume(ctx, hash, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("second Consume = %v, want entity.ErrNotFound", err)
	}
	if _, err := store.OAuthCodes.Lookup(ctx, hash, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Lookup consumed = %v, want entity.ErrNotFound", err)
	}

	expiredHash := []byte("code-2")
	if err := store.OAuthCodes.Create(ctx, auth.OAuthCode{
		CodeHash:      expiredHash,
		ClientID:      "client",
		UserID:        user.ID,
		RedirectURI:   "https://example.com/callback",
		Scopes:        []string{},
		Audience:      "mcp",
		CodeChallenge: "challenge",
		ExpiresAt:     now.Add(-time.Second),
		CreatedAt:     now.Add(-time.Minute),
	}); err != nil {
		t.Fatalf("Create expired: %v", err)
	}
	if _, err := store.OAuthCodes.Lookup(ctx, expiredHash, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Lookup expired = %v, want entity.ErrNotFound", err)
	}
}
