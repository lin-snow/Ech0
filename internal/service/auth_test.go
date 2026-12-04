package service_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/service"
)

func newAuth(t *testing.T) (*service.AuthService, *repository.Credentials) {
	t.Helper()
	return newAuthWith(t, service.AuthOptions{})
}

func newAuthWith(t *testing.T, opts service.AuthOptions) (*service.AuthService, *repository.Credentials) {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "auth.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	users := repository.NewUsers(database.DB())
	creds := repository.NewCredentials(database.DB())
	auth := service.NewAuthService(nil, users, repository.NewPasswords(database.DB()), creds, eventbus.New(eventbus.Options{}), opts)
	return auth, creds
}

func TestRegisterLoginSessionAndLogout(t *testing.T) {
	ctx := context.Background()
	auth, creds := newAuth(t)
	registered, err := auth.Register(ctx, service.RegisterInput{Username: "alice", Password: "correct horse"})
	if err != nil {
		t.Fatal(err)
	}
	if registered.Session.User.Role != entity.UserRoleOwner {
		t.Fatalf("first role = %s", registered.Session.User.Role)
	}
	if _, err := auth.Register(ctx, service.RegisterInput{Username: "bob", Password: "correct horse"}); err != nil {
		t.Fatal(err)
	}

	record, err := creds.Resolve(ctx, authn.HashSecret(registered.Secret), entity.CredentialKindSession)
	if err != nil {
		t.Fatal(err)
	}
	if record.UserID != registered.Session.User.ID || record.Role != entity.UserRoleOwner {
		t.Fatalf("record = %+v", record)
	}

	login, err := auth.Login(ctx, "alice", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	principal := authz.NewActor(authn.NewIdentity(login.Session.User.ID, authn.KindSession, login.Session.User.Role, entity.UserStatusActive, "web", login.Session.CredentialID, nil))
	if err := auth.Logout(ctx, principal); err != nil {
		t.Fatal(err)
	}
	if _, err := creds.Resolve(ctx, authn.HashSecret(login.Secret), entity.CredentialKindSession); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("logout resolve = %v", err)
	}
}

func TestTokenAndPasswordChange(t *testing.T) {
	ctx := context.Background()
	auth, creds := newAuth(t)
	registered, err := auth.Register(ctx, service.RegisterInput{Username: "alice", Password: "correct horse"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = auth.Register(ctx, service.RegisterInput{Username: "bob", Password: "correct horse"})
	if err != nil {
		t.Fatal(err)
	}
	bobLogin, err := auth.Login(ctx, "bob", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	member := authz.NewActor(authn.NewIdentity(bobLogin.Session.User.ID, authn.KindSession, bobLogin.Session.User.Role, entity.UserStatusActive, "web", bobLogin.Session.CredentialID, nil))
	owner := authz.NewActor(authn.NewIdentity(registered.Session.User.ID, authn.KindSession, registered.Session.User.Role, entity.UserStatusActive, "web", registered.Session.CredentialID, nil))
	token, credential, err := auth.CreateToken(ctx, member, service.TokenInput{
		Name: "ci", Scopes: []string{string(authz.ScopeEchoRead)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if credential.Kind != entity.CredentialKindToken {
		t.Fatalf("kind = %s", credential.Kind)
	}
	record, err := creds.Resolve(ctx, authn.HashSecret(token), entity.CredentialKindToken)
	if err != nil {
		t.Fatal(err)
	}
	if len(record.Scopes) != 1 || record.Scopes[0] != string(authz.ScopeEchoRead) {
		t.Fatalf("scopes = %v", record.Scopes)
	}
	if _, _, err := auth.CreateToken(ctx, member, service.TokenInput{Name: "bad", Scopes: []string{string(authz.ScopeUserTransfer)}}); err == nil {
		t.Fatal("member token must not receive user:transfer")
	}
	if _, _, err := auth.CreateToken(ctx, member, service.TokenInput{Name: "empty"}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("empty scopes: %v, want InvalidArgument", err)
	}

	result, err := auth.ChangePassword(ctx, owner, "correct horse", "new correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if result.Secret == "" || result.Secret == registered.Secret {
		t.Fatal("password change must issue a new session")
	}
	if _, err := auth.Login(ctx, "alice", "correct horse"); err == nil {
		t.Fatal("old password still works")
	}
	if _, err := auth.Login(ctx, "alice", "new correct horse"); err != nil {
		t.Fatal(err)
	}
}

func TestRevokeOtherSessionsKeepsCurrentAndTokens(t *testing.T) {
	ctx := context.Background()
	auth, creds := newAuth(t)
	registered, err := auth.Register(ctx, service.RegisterInput{Username: "alice", Password: "correct horse"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := auth.Login(ctx, "alice", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	current := authz.NewActor(authn.NewIdentity(
		second.Session.User.ID, authn.KindSession, second.Session.User.Role,
		entity.UserStatusActive, "web", second.Session.CredentialID, nil,
	))
	token, _, err := auth.CreateToken(ctx, current, service.TokenInput{
		Name: "ci", Scopes: []string{string(authz.ScopeEchoRead)},
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := auth.RevokeOtherSessions(ctx, current); err != nil {
		t.Fatal(err)
	}
	if _, err := creds.Resolve(ctx, authn.HashSecret(registered.Secret), entity.CredentialKindSession); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("other session resolve = %v, want revoked", err)
	}
	if _, err := creds.Resolve(ctx, authn.HashSecret(second.Secret), entity.CredentialKindSession); err != nil {
		t.Fatalf("current session was revoked: %v", err)
	}
	if _, err := creds.Resolve(ctx, authn.HashSecret(token), entity.CredentialKindToken); err != nil {
		t.Fatalf("API token was revoked: %v", err)
	}
}

func TestAuthServiceRejectsAnonymous(t *testing.T) {
	ctx := context.Background()
	auth, _ := newAuth(t)
	credentialID := entity.CredentialID{1}
	cases := map[string]func() error{
		"logout": func() error { return auth.Logout(ctx, authz.Anonymous) },
		"session": func() error {
			_, err := auth.Session(ctx, authz.Anonymous)
			return err
		},
		"change password": func() error {
			_, err := auth.ChangePassword(ctx, authz.Anonymous, "old", "new")
			return err
		},
		"list credentials": func() error {
			_, err := auth.ListCredentials(ctx, authz.Anonymous)
			return err
		},
		"create token": func() error {
			_, _, err := auth.CreateToken(ctx, authz.Anonymous, service.TokenInput{Name: "x"})
			return err
		},
		"revoke credential": func() error {
			return auth.RevokeCredential(ctx, authz.Anonymous, credentialID)
		},
		"revoke other sessions": func() error {
			return auth.RevokeOtherSessions(ctx, authz.Anonymous)
		},
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			if err := call(); !errors.Is(err, authz.ErrUnauthenticated) {
				t.Fatalf("err = %v, want ErrUnauthenticated", err)
			}
		})
	}
}

func TestRegisterUserLimit(t *testing.T) {
	ctx := context.Background()
	auth, _ := newAuthWith(t, service.AuthOptions{MaxUsers: 1})

	if _, err := auth.Register(ctx, service.RegisterInput{Username: "first", Password: "correct horse"}); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Register(ctx, service.RegisterInput{Username: "second", Password: "correct horse"}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("limit = %v", err)
	}
}

func TestRegisterRejectsDisplayNameEmail(t *testing.T) {
	auth, _ := newAuth(t)
	_, err := auth.Register(context.Background(), service.RegisterInput{
		Username: "alice", Password: "correct horse", Email: "Alice <alice@example.com>",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("display-name email = %v", err)
	}
}
