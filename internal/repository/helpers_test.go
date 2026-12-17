package repository_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
)

// newTestStore opens one migrated database per test and returns the single
// composition root, so every aggregate in the fixture shares one connection
// and one schema.
func newTestStore(t *testing.T) *repository.Store {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "repo.db")})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return repository.NewStore(database.DB())
}

func newTestUser(t *testing.T, store *repository.Store) entity.User {
	t.Helper()
	id := uuid.NewV7()
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(id), time.Now().UTC()),
		Username: "member-" + id.String()[24:],
		Role:     entity.UserRoleMember,
		Status:   entity.UserStatusActive,
	}
	if err := store.Users.Create(context.Background(), user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return user
}

func newTestEcho(t *testing.T, store *repository.Store, author entity.User) entity.Echo {
	t.Helper()
	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), author.ID, time.Now().UTC())
	echo.Content = "hello"
	if err := store.Echoes.Create(context.Background(), echo); err != nil {
		t.Fatalf("create echo: %v", err)
	}
	return echo
}
