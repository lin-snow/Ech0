package service_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/service"
)

type userFixture struct {
	svc    *service.UserService
	users  *repository.Users
	creds  *repository.Credentials
	files  *repository.Files
	owner  entity.User
	admin  entity.User
	member entity.User
}

func newUserFixture(t *testing.T) *userFixture {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "users.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	users := repository.NewUsers(database.DB())
	creds := repository.NewCredentials(database.DB())
	files := repository.NewFiles(database.DB())
	now := time.Now().UTC().Truncate(time.Microsecond)
	f := &userFixture{users: users, creds: creds, files: files}
	f.owner = testUser(t, "owner", entity.UserRoleOwner, now)
	f.admin = testUser(t, "admin", entity.UserRoleAdmin, now.Add(time.Second))
	f.member = testUser(t, "member", entity.UserRoleMember, now.Add(2*time.Second))
	for _, user := range []entity.User{f.owner, f.admin, f.member} {
		if err := users.Create(context.Background(), user); err != nil {
			t.Fatalf("create %s: %v", user.Username, err)
		}
	}
	f.svc = service.NewUserService(users, userFileReader{f.files}, creds, eventbus.New(eventbus.Options{}))
	return f
}

type userFileReader struct{ files *repository.Files }

func (r userFileReader) Get(ctx context.Context, _ authz.Actor, id entity.FileID) (entity.File, error) {
	return r.files.Get(ctx, id)
}

func testUser(t *testing.T, name string, role entity.UserRole, created time.Time) entity.User {
	t.Helper()
	return entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), created),
		Username: name,
		Email:    name + "@example.com",
		Role:     role,
		Status:   entity.UserStatusActive,
	}
}

func insertFile(t *testing.T, f *userFixture, id entity.FileID, uploader entity.UserID) {
	t.Helper()
	now := time.Now().UTC()
	if err := f.files.Insert(context.Background(), entity.File{
		Mutable:    entity.NewMutable(id, now),
		Kind:       entity.FileKindManaged,
		UploaderID: uploader,
		Name:       "avatar.png",
		MIMEType:   "image/png",
		Size:       3,
		StorageID:  "local",
		StorageKey: id.String(),
	}); err != nil {
		t.Fatalf("insert file: %v", err)
	}
}

func principalFor(user entity.User) authz.Actor {
	return authz.NewActor(authn.NewIdentity(user.ID, authn.KindSession, user.Role, user.Status, "web", entity.CredentialID{}, nil))
}

func ctxFor(user entity.User) context.Context {
	return authz.WithActor(context.Background(), principalFor(user))
}

func TestUserListPaginates(t *testing.T) {
	f := newUserFixture(t)
	ctx := ctxFor(f.owner)

	first, err := f.svc.List(ctx, principalFor(f.owner), service.UserListInput{PageSize: 2})
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if len(first.Items) != 2 || first.Items[0].ID != f.member.ID || first.NextPageToken == "" {
		t.Fatalf("first page = %+v", first)
	}
	second, err := f.svc.List(ctx, principalFor(f.owner), service.UserListInput{PageSize: 2, PageToken: first.NextPageToken})
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if len(second.Items) != 1 || second.Items[0].ID != f.owner.ID || second.NextPageToken != "" {
		t.Fatalf("second page = %+v", second)
	}

	if _, err := f.svc.List(ctxFor(f.admin), principalFor(f.admin), service.UserListInput{PageToken: first.NextPageToken}); err == nil {
		t.Fatal("a token issued to the owner must not be accepted for an admin")
	}
}

func TestUpdateCurrentUserReplacesProfileAndClearsAvatar(t *testing.T) {
	f := newUserFixture(t)
	fileID := entity.FileID(uuid.NewV7())
	insertFile(t, f, fileID, f.member.ID)
	ctx := ctxFor(f.member)

	updated, err := f.svc.UpdateCurrentUser(ctx, principalFor(f.member), service.UpdateCurrentUserInput{
		Username:     "renamed",
		Email:        "Renamed@Example.com",
		AvatarFileID: fileID.Format(),
		Locale:       "zh-CN",
		Timezone:     "Asia/Shanghai",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Username != "renamed" || updated.Email != "renamed@example.com" || updated.AvatarFileID == nil || *updated.AvatarFileID != fileID {
		t.Fatalf("updated = %+v", updated)
	}
	if updated.Version != f.member.Version+1 {
		t.Fatalf("version = %d, want %d", updated.Version, f.member.Version+1)
	}

	cleared, err := f.svc.UpdateCurrentUser(ctx, principalFor(f.member), service.UpdateCurrentUserInput{
		Username:        "renamed",
		Email:           "renamed@example.com",
		Locale:          "zh-CN",
		Timezone:        "Asia/Shanghai",
		ExpectedVersion: &updated.Version,
	})
	if err != nil {
		t.Fatalf("clear avatar: %v", err)
	}
	if cleared.AvatarFileID != nil {
		t.Fatalf("avatar = %v, want nil", cleared.AvatarFileID)
	}
}

func TestUpdateCurrentUserRejectsAnotherUsersAvatar(t *testing.T) {
	f := newUserFixture(t)
	fileID := entity.FileID(uuid.NewV7())
	insertFile(t, f, fileID, f.admin.ID)

	_, err := f.svc.UpdateCurrentUser(ctxFor(f.member), principalFor(f.member), service.UpdateCurrentUserInput{
		Username:     "member",
		AvatarFileID: fileID.Format(),
	})
	if err == nil {
		t.Fatal("another user's file must not become the avatar")
	}
}

func TestDisableRevokesCredentials(t *testing.T) {
	f := newUserFixture(t)
	now := time.Now().UTC()
	if err := f.creds.Insert(context.Background(), entity.Credential{
		Base:       entity.Base[entity.CredentialID]{ID: entity.CredentialID(uuid.NewV7()), CreatedAt: now},
		UserID:     f.member.ID,
		Kind:       entity.CredentialKindSession,
		SecretHash: []byte("hash"),
		ExpiresAt:  now.Add(time.Hour),
		UpdatedAt:  now,
	}); err != nil {
		t.Fatalf("insert credential: %v", err)
	}

	if _, err := f.svc.UpdateStatus(ctxFor(f.owner), principalFor(f.owner), f.member.ID, string(entity.UserStatusDisabled), nil); err != nil {
		t.Fatalf("disable: %v", err)
	}
	active, err := f.creds.List(context.Background(), f.member.ID)
	if err != nil {
		t.Fatalf("list credentials: %v", err)
	}
	if len(active) != 0 {
		t.Fatalf("active credentials = %d, want 0", len(active))
	}
}

func TestDisableConflictDoesNotRevokeCredentials(t *testing.T) {
	f := newUserFixture(t)
	now := time.Now().UTC()
	if err := f.creds.Insert(context.Background(), entity.Credential{
		Base:       entity.Base[entity.CredentialID]{ID: entity.CredentialID(uuid.NewV7()), CreatedAt: now},
		UserID:     f.member.ID,
		Kind:       entity.CredentialKindSession,
		SecretHash: []byte("hash"),
		ExpiresAt:  now.Add(time.Hour),
		UpdatedAt:  now,
	}); err != nil {
		t.Fatalf("insert credential: %v", err)
	}
	stale := f.member.Version + 1
	if _, err := f.svc.UpdateStatus(ctxFor(f.owner), principalFor(f.owner), f.member.ID, string(entity.UserStatusDisabled), &stale); err == nil {
		t.Fatal("stale version must fail")
	}
	active, err := f.creds.List(context.Background(), f.member.ID)
	if err != nil {
		t.Fatalf("list credentials: %v", err)
	}
	if len(active) != 1 {
		t.Fatalf("active credentials = %d, want 1 after failed update", len(active))
	}
}

func TestAdminCannotManageAdmin(t *testing.T) {
	f := newUserFixture(t)
	other := testUser(t, "other-admin", entity.UserRoleAdmin, time.Now().UTC().Add(3*time.Second))
	if err := f.users.Create(context.Background(), other); err != nil {
		t.Fatalf("create other admin: %v", err)
	}
	if _, err := f.svc.UpdateRole(ctxFor(f.admin), principalFor(f.admin), other.ID, string(entity.UserRoleMember), nil); err == nil {
		t.Fatal("an admin must not demote another admin")
	}
	if _, err := f.svc.UpdateRole(ctxFor(f.admin), principalFor(f.admin), f.member.ID, string(entity.UserRoleAdmin), nil); err == nil {
		t.Fatal("an admin must not grant admin")
	}
}

func TestTransferOwnershipRequiresAdmin(t *testing.T) {
	f := newUserFixture(t)
	if _, err := f.svc.TransferOwnership(ctxFor(f.owner), principalFor(f.owner), f.member.ID, nil); err == nil {
		t.Fatal("a member must not receive ownership")
	}
	if _, err := f.svc.UpdateStatus(ctxFor(f.owner), principalFor(f.owner), f.owner.ID, string(entity.UserStatusDisabled), nil); err == nil {
		t.Fatal("the owner must not be disabled")
	}

	if _, err := f.svc.UpdateRole(ctxFor(f.owner), principalFor(f.owner), f.member.ID, string(entity.UserRoleAdmin), nil); err != nil {
		t.Fatalf("promote member: %v", err)
	}
	if _, err := f.svc.TransferOwnership(ctxFor(f.owner), principalFor(f.owner), f.member.ID, nil); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	oldOwner, err := f.users.Get(context.Background(), f.owner.ID)
	if err != nil {
		t.Fatalf("get old owner: %v", err)
	}
	newOwner, err := f.users.Get(context.Background(), f.member.ID)
	if err != nil {
		t.Fatalf("get new owner: %v", err)
	}
	if oldOwner.Role != entity.UserRoleAdmin || newOwner.Role != entity.UserRoleOwner {
		t.Fatalf("roles = %q, %q", oldOwner.Role, newOwner.Role)
	}
}

func TestUpdateCurrentUserRequiresUserWrite(t *testing.T) {
	f := newUserFixture(t)
	token := authz.NewActor(authn.NewIdentity(
		f.member.ID, authn.KindToken, f.member.Role, f.member.Status, "api",
		entity.CredentialID(uuid.New()), []string{string(authz.ScopeEchoRead)},
	))
	if _, err := f.svc.UpdateCurrentUser(context.Background(), token, service.UpdateCurrentUserInput{Username: "member"}); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("echo:read token update = %v, want ErrDenied", err)
	}
}

func TestUserAdminPreflightDoesNotLeakExistence(t *testing.T) {
	f := newUserFixture(t)
	missing := entity.UserID(uuid.New())
	if _, err := f.svc.UpdateStatus(context.Background(), principalFor(f.member), missing, "active", nil); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("member probe = %v, want ErrDenied", err)
	}
	if _, err := f.svc.UpdateStatus(context.Background(), authz.Anonymous, missing, "active", nil); !errors.Is(err, authz.ErrUnauthenticated) {
		t.Fatalf("anonymous probe = %v, want ErrUnauthenticated", err)
	}
}
