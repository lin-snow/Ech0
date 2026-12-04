package authz_test

import (
	"context"
	"errors"
	"testing"

	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

func TestRoleScopes(t *testing.T) {
	member := authz.ScopesForRole("member")
	if !member.Has(authz.ScopeEchoRead) || !member.Has(authz.ScopeEchoPrivate) {
		t.Fatalf("member scopes = %v", member.List())
	}
	if member.Has(authz.ScopeEchoManage) {
		t.Fatal("member must not manage echoes")
	}
	if member.Has(authz.ScopeWebhookRead) || member.Has(authz.ScopeWebhookWrite) {
		t.Fatal("member must not manage webhooks")
	}
	admin := authz.ScopesForRole("admin")
	if !admin.Has(authz.ScopeEchoManage) || !admin.Has(authz.ScopeUserManage) {
		t.Fatalf("admin scopes = %v", admin.List())
	}
	if !admin.Has(authz.ScopeWebhookRead) || !admin.Has(authz.ScopeWebhookWrite) {
		t.Fatalf("admin webhook scopes = %v", admin.List())
	}
	if admin.Has(authz.ScopeUserTransfer) {
		t.Fatal("admin must not transfer ownership")
	}
}

func TestRequire(t *testing.T) {
	ctx := context.Background()
	if _, err := authz.Require(ctx, authz.EchoCreate); err == nil {
		t.Fatal("anonymous write must require a credential")
	}

	member := actor(entity.UserID{1}, authn.KindSession, nil)
	ctx = authz.WithActor(ctx, member)
	if _, err := authz.Require(ctx, authz.EchoCreate); err != nil {
		t.Fatalf("member write: %v", err)
	}
	if _, err := authz.Require(ctx, authz.UserStatus); err == nil {
		t.Fatal("member manage must be denied")
	}
}

func TestDecideVisibility(t *testing.T) {
	author := entity.UserID{1}
	viewer := actor(entity.UserID{2}, authn.KindSession, nil)
	private := authz.Resource{Type: authz.ResourceEcho, OwnerID: author, Visibility: "private"}
	if err := authz.Authorize(viewer, authz.EchoRead, private); err == nil {
		t.Fatal("private echo must not be readable by another member")
	}
	authorActor := actor(author, authn.KindSession, nil)
	if err := authz.Authorize(authorActor, authz.EchoRead, private); err != nil {
		t.Fatalf("author read: %v", err)
	}
	public := authz.Resource{Type: authz.ResourceEcho, OwnerID: author, Visibility: "public"}
	if err := authz.Authorize(authz.Anonymous, authz.EchoRead, public); err != nil {
		t.Fatalf("anonymous public read: %v", err)
	}
	if err := authz.Authorize(viewer, authz.EchoDelete, public); err == nil {
		t.Fatal("non-author must not delete")
	}
}

func TestDecisionErrorShape(t *testing.T) {
	err := authz.Authorize(authz.Anonymous, authz.EchoRead, authz.Resource{Type: authz.ResourceEcho, Visibility: "protected"})
	if err == nil {
		t.Fatal("protected read must require a credential")
	}
}

func actor(id entity.UserID, kind authn.Kind, scopes []string) authz.Actor {
	return authz.NewActor(authn.NewIdentity(id, kind, entity.UserRoleMember, entity.UserStatusActive, "web", entity.CredentialID{}, scopes))
}

func TestAdmitAccessLevels(t *testing.T) {
	member := actor(entity.UserID{1}, authn.KindSession, nil)
	token := actor(entity.UserID{1}, authn.KindToken, []string{string(authz.ScopeEchoWrite)})

	cases := []struct {
		name   string
		actor  authz.Actor
		action authz.Action
		want   error
	}{
		{"anonymous write", authz.Anonymous, authz.EchoCreate, authz.ErrUnauthenticated},
		{"session write", member, authz.EchoCreate, nil},
		{"token write", token, authz.EchoCreate, nil},
		{"anonymous public read", authz.Anonymous, authz.EchoRead, nil},
		{"anonymous session action", authz.Anonymous, authz.SessionRevoke, authz.ErrUnauthenticated},
		{"token session action", token, authz.SessionRevoke, authz.ErrDenied},
		{"session session action", member, authz.SessionRevoke, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := authz.Admit(tc.actor, tc.action); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}
