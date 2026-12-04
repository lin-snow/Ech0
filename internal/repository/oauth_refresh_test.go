package repository_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
)

func TestRefreshTokenRotationAndReuse(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, db.Config{Path: filepath.Join(t.TempDir(), "refresh.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()

	users := repository.NewUsers(database.DB())
	now := time.Now().UTC()
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.New()), now),
		Username: "alice",
		Role:     entity.UserRoleMember,
		Status:   entity.UserStatusActive,
	}
	if err := users.Create(ctx, user); err != nil {
		t.Fatal(err)
	}

	refresh := repository.NewOAuthRefreshTokens(database.DB())
	first := repository.OAuthRefreshToken{
		TokenHash: []byte("first"), FamilyID: "family", ClientID: "client",
		UserID: user.ID, Scopes: []string{"echo:read"}, Audience: "mcp",
		ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}
	if err := refresh.Create(ctx, first); err != nil {
		t.Fatal(err)
	}

	second := repository.OAuthRefreshToken{
		TokenHash: []byte("second"), ExpiresAt: now.Add(2 * time.Hour), CreatedAt: now,
	}
	old, err := refresh.Rotate(ctx, []byte("first"), now, second)
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if old.UserID != user.ID || old.FamilyID != "family" {
		t.Fatalf("old = %+v", old)
	}

	// Reusing the consumed token is detected and revokes the family.
	if _, err := refresh.Rotate(ctx, []byte("first"), now, repository.OAuthRefreshToken{
		TokenHash: []byte("third"), ExpiresAt: now.Add(3 * time.Hour), CreatedAt: now,
	}); !errors.Is(err, repository.ErrOAuthReuse) {
		t.Fatalf("reuse = %v, want ErrOAuthReuse", err)
	}

	// The replacement is now revoked as part of the family.
	if _, err := refresh.Rotate(ctx, []byte("second"), now, repository.OAuthRefreshToken{
		TokenHash: []byte("fourth"), ExpiresAt: now.Add(4 * time.Hour), CreatedAt: now,
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("family revoke = %v, want ErrNotFound", err)
	}
}
