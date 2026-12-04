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
	"github.com/lin-snow/ech0/internal/pagination"
	"github.com/lin-snow/ech0/internal/repository"
)

func newUsersRepo(t *testing.T) *repository.Users {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "users.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return repository.NewUsers(database.DB())
}

func newUser(t *testing.T, username string, role entity.UserRole, created time.Time) entity.User {
	t.Helper()
	return entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), created),
		Username: username,
		Email:    username + "@example.com",
		Role:     role,
		Status:   entity.UserStatusActive,
	}
}

func TestUsersListIsNewestFirst(t *testing.T) {
	repo := newUsersRepo(t)
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Microsecond)
	first := newUser(t, "first", entity.UserRoleOwner, base)
	second := newUser(t, "second", entity.UserRoleAdmin, base.Add(time.Second))
	third := newUser(t, "third", entity.UserRoleMember, base.Add(2*time.Second))
	for _, user := range []entity.User{first, second, third} {
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("create %s: %v", user.Username, err)
		}
	}

	page, err := repo.List(ctx, nil, 2)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(page) != 2 || page[0].ID != third.ID || page[1].ID != second.ID {
		t.Fatalf("page = %v, want third, second", page)
	}

	last := page[len(page)-1]
	after := &pagination.Key{Sort: last.CreatedAt.UnixNano(), ID: last.ID.String()}
	page, err = repo.List(ctx, after, 2)
	if err != nil {
		t.Fatalf("list after: %v", err)
	}
	if len(page) != 1 || page[0].ID != first.ID {
		t.Fatalf("after = %v, want first", page)
	}
}

func TestTransferOwnerChecksBothVersions(t *testing.T) {
	repo := newUsersRepo(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	owner := newUser(t, "owner", entity.UserRoleOwner, now)
	admin := newUser(t, "admin", entity.UserRoleAdmin, now.Add(time.Second))
	for _, user := range []entity.User{owner, admin} {
		if err := repo.Create(ctx, user); err != nil {
			t.Fatalf("create %s: %v", user.Username, err)
		}
	}

	if _, _, err := repo.TransferOwner(ctx, owner.ID, admin.ID, owner.Version, admin.Version+1, now); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("stale target version error = %v, want ErrConflict", err)
	}
	got, err := repo.Get(ctx, owner.ID)
	if err != nil {
		t.Fatalf("get owner: %v", err)
	}
	if got.Role != entity.UserRoleOwner {
		t.Fatalf("owner role after conflict = %q, want owner", got.Role)
	}

	from, to, err := repo.TransferOwner(ctx, owner.ID, admin.ID, owner.Version, admin.Version, now)
	if err != nil {
		t.Fatalf("transfer: %v", err)
	}
	if from.Role != entity.UserRoleAdmin || to.Role != entity.UserRoleOwner {
		t.Fatalf("roles after transfer = %q, %q", from.Role, to.Role)
	}
}
