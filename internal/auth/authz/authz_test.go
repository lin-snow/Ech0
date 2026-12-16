package authz_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

func TestRoleScopes(t *testing.T) {
	member := authz.ScopesForRole("member")
	if !member.Has(authz.ScopeEchoRead) {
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
	if admin.Has(authz.ScopeUserTransfer) || admin.Has(authz.ScopeUserPurge) {
		t.Fatal("admin must not transfer ownership or purge accounts")
	}
	owner := authz.ScopesForRole("owner")
	if !owner.Has(authz.ScopeUserTransfer) || !owner.Has(authz.ScopeUserPurge) {
		t.Fatalf("owner scopes = %v", owner.List())
	}
}

func TestUserPurgePolicy(t *testing.T) {
	owner := ownerActor(entity.UserID{1})
	admin := adminActor(entity.UserID{1})
	targetID := entity.UserID{2}
	member := entity.User{
		Mutable: entity.NewMutable(targetID, time.Now()),
		Role:    entity.UserRoleMember,
		Status:  entity.UserStatusActive,
	}
	ownerTarget := member
	ownerTarget.Role = entity.UserRoleOwner

	cases := []struct {
		name   string
		actor  authz.Actor
		target entity.User
		want   authz.Reason
	}{
		{"owner purges member", owner, member, ""},
		{"admin purges member", admin, member, authz.ReasonScopeMissing},
		{"owner purges self", owner, entity.User{
			Mutable: entity.NewMutable(entity.UserID{1}, time.Now()),
			Role:    entity.UserRoleOwner,
			Status:  entity.UserStatusActive,
		}, authz.ReasonRoleInsufficient},
		{"owner purges owner", owner, ownerTarget, authz.ReasonRoleInsufficient},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reasonOf(t, authz.Authorize(tc.actor, authz.UserPurge, authz.UserPurgeResource(tc.target))); got != tc.want {
				t.Fatalf("Authorize = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAnonymousAndUnknownRoleHoldNoScopes(t *testing.T) {
	for _, role := range []string{"", "guest"} {
		if got := authz.ScopesForRole(role).List(); len(got) != 0 {
			t.Fatalf("ScopesForRole(%q) = %v, want none", role, got)
		}
	}
	anon := authz.NewActor(auth.Anonymous())
	if anon.Authenticated() {
		t.Fatal("anonymous identity produced an authenticated actor")
	}
	if got := anon.ScopeList(); len(got) != 0 {
		t.Fatalf("anonymous actor scopes = %v", got)
	}
}

func TestAdmitAccessLevels(t *testing.T) {
	now := time.Now()
	fresh := session(entity.UserID{1}, now)
	stale := session(entity.UserID{1}, now.Add(-authz.MaxAuthAge-time.Minute))
	token := tokenActor(entity.UserID{1}, authz.ScopeEchoWrite)
	scopeless := tokenActor(entity.UserID{1})

	cases := []struct {
		name   string
		actor  authz.Actor
		action authz.Action
		want   authz.Reason
	}{
		{"anonymous write", authz.Anonymous, authz.EchoCreate, authz.ReasonUnauthenticated},
		{"session write", fresh, authz.EchoCreate, ""},
		{"token write", token, authz.EchoCreate, ""},
		{"token without the action scope", scopeless, authz.EchoCreate, authz.ReasonScopeMissing},
		{"anonymous public read", authz.Anonymous, authz.EchoRead, ""},
		{"anonymous session action", authz.Anonymous, authz.SessionRevoke, authz.ReasonUnauthenticated},
		{"token session action", token, authz.SessionRevoke, authz.ReasonSessionRequired},
		{"session session action", fresh, authz.SessionRevoke, ""},
		{"stale session recent action", stale, authz.CredentialCreate, authz.ReasonSessionStale},
		{"fresh session recent action", fresh, authz.CredentialCreate, ""},
		{"token recent action", token, authz.CredentialCreate, authz.ReasonSessionRequired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reasonOf(t, authz.Admit(tc.actor, tc.action)); got != tc.want {
				t.Fatalf("Admit = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAuthenticatedAtDecidesFreshness(t *testing.T) {
	// A session created a day ago is fresh when the subject proved itself just
	// now: creation time must not participate in the window.
	now := time.Now()
	fresh := sessionActor(entity.UserID{1}, entity.UserRoleOwner, now)
	if got := reasonOf(t, authz.Admit(fresh, authz.UserTransfer)); got != "" {
		t.Fatalf("recent proof = %q, want allowed", got)
	}
	stale := sessionActor(entity.UserID{1}, entity.UserRoleOwner, now.Add(-authz.MaxAuthAge-time.Minute))
	if got := reasonOf(t, authz.Admit(stale, authz.UserTransfer)); got != authz.ReasonSessionStale {
		t.Fatalf("old proof = %q, want %q", got, authz.ReasonSessionStale)
	}
}

func TestZeroAuthTimeIsNeverFresh(t *testing.T) {
	// A credential row without a proof time must fail the freshness check
	// closed rather than pass it.
	zero := authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			UserID: entity.UserID{1},
			Kind:   entity.CredentialKindSession,
		},
		Role:   entity.UserRoleOwner,
		Status: entity.UserStatusActive,
	}))
	if got := reasonOf(t, authz.Admit(zero, authz.UserTransfer)); got != authz.ReasonSessionStale {
		t.Fatalf("zero timestamp = %q, want %q", got, authz.ReasonSessionStale)
	}
}

func TestRecordPolicies(t *testing.T) {
	author := entity.UserID{1}
	stranger := entity.UserID{2}
	member := session(stranger, time.Now())
	authorActor := session(author, time.Now())
	admin := adminActor(stranger)

	base := authz.Resource{Type: authz.ResourceEcho, ID: "e1", OwnerID: author, Visibility: entity.VisibilityPublic}
	private := base
	private.Visibility = entity.VisibilityPrivate
	protected := base
	protected.Visibility = entity.VisibilityProtected
	public := base

	cases := []struct {
		name   string
		actor  authz.Actor
		action authz.Action
		r      authz.Resource
		want   authz.Reason
	}{
		{"private read by stranger", member, authz.EchoRead, private, authz.ReasonHidden},
		{"private read by author", authorActor, authz.EchoRead, private, ""},
		{"protected read anonymously", authz.Anonymous, authz.EchoRead, protected, authz.ReasonUnauthenticated},
		{"protected read by member", member, authz.EchoRead, protected, ""},
		{"public read anonymously", authz.Anonymous, authz.EchoRead, public, ""},
		{"delete by non-author", member, authz.EchoDelete, public, authz.ReasonHidden},
		{"delete by manager", admin, authz.EchoDelete, public, ""},
		{"delete private row by manager", admin, authz.EchoDelete, private, authz.ReasonHidden},
		{"comment delete by author", authorActor, authz.CommentDelete, authz.Resource{
			Type: authz.ResourceComment, OwnerID: author,
		}, ""},
		{"comment delete by stranger", member, authz.CommentDelete, authz.Resource{
			Type: authz.ResourceComment, OwnerID: author,
		}, authz.ReasonHidden},
		{"member changes a role", member, authz.UserRole, authz.Resource{
			Type: authz.ResourceUser, TargetID: entity.UserID{3}, TargetRole: entity.UserRoleMember,
		}, authz.ReasonScopeMissing},
		{"admin promotes a member", admin, authz.UserRole, authz.Resource{
			Type: authz.ResourceUser, TargetID: entity.UserID{3}, TargetRole: entity.UserRoleMember,
			AssignRole: entity.UserRoleAdmin,
		}, authz.ReasonRoleInsufficient},
		{"owner promotes a member", ownerActor(entity.UserID{4}), authz.UserRole, authz.Resource{
			Type: authz.ResourceUser, TargetID: entity.UserID{3}, TargetRole: entity.UserRoleMember,
			AssignRole: entity.UserRoleAdmin,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reasonOf(t, authz.Authorize(tc.actor, tc.action, tc.r)); got != tc.want {
				t.Fatalf("Authorize = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRequire(t *testing.T) {
	ctx := context.Background()
	if _, err := authz.Require(ctx, authz.EchoCreate); reasonOf(t, err) != authz.ReasonUnauthenticated {
		t.Fatal("anonymous write must require a credential")
	}

	ctx = authz.WithActor(ctx, session(entity.UserID{1}, time.Now()))
	if _, err := authz.Require(ctx, authz.EchoCreate); err != nil {
		t.Fatalf("member write: %v", err)
	}
	// Require is admission only: a member lacks user:manage, so the scope is
	// refused before any record policy could run.
	if _, err := authz.Require(ctx, authz.UserStatus); reasonOf(t, err) != authz.ReasonScopeMissing {
		t.Fatal("member manage must be refused at admission")
	}
	ctx = authz.WithActor(ctx, adminActor(entity.UserID{1}))
	if _, err := authz.Require(ctx, authz.UserStatus); err != nil {
		t.Fatalf("admin admission: %v", err)
	}
}

func TestDenialNamesTheAction(t *testing.T) {
	_, err := authz.Require(context.Background(), authz.UserStatus)
	var d *authz.DenialError
	if !errors.As(err, &d) {
		t.Fatalf("want *authz.DenialError, got %v", err)
	}
	if d.Action != "user.status" {
		t.Fatalf("action = %q, want user.status", d.Action)
	}
	if !strings.Contains(d.Error(), "user.status") {
		t.Fatalf("message %q must name the action", d.Error())
	}
}

func TestDeclarationsAreWellFormed(t *testing.T) {
	seen := make(map[string]bool)
	for _, a := range authz.All() {
		name := a.Name()
		if name == "" {
			t.Fatal("unnamed action")
		}
		if !strings.Contains(name, ".") {
			t.Fatalf("%q: name must be <resource>.<verb>", name)
		}
		if seen[name] {
			t.Fatalf("%q declared twice", name)
		}
		seen[name] = true
	}
	// The sensitive actions must be freshness-gated. This is the one property
	// of an Action the package cannot assert about itself.
	for _, a := range []authz.Action{authz.UserTransfer, authz.UserPurge, authz.CredentialCreate} {
		stale := session(entity.UserID{1}, time.Now().Add(-authz.MaxAuthAge-time.Minute))
		if got := reasonOf(t, authz.Admit(stale, a)); got != authz.ReasonSessionStale {
			t.Fatalf("%s: stale session = %q, want %q", a.Name(), got, authz.ReasonSessionStale)
		}
	}
}

func session(id entity.UserID, at time.Time) authz.Actor {
	return authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			Base:     entity.Base[entity.CredentialID]{ID: entity.CredentialID{1}, CreatedAt: at.Add(-24 * time.Hour)},
			UserID:   id,
			Kind:     entity.CredentialKindSession,
			Audience: "web",
			AuthAt:   at,
		},
		Role:   entity.UserRoleMember,
		Status: entity.UserStatusActive,
	}))
}

func adminActor(id entity.UserID) authz.Actor {
	return sessionActor(id, entity.UserRoleAdmin, time.Now())
}

func ownerActor(id entity.UserID) authz.Actor {
	return sessionActor(id, entity.UserRoleOwner, time.Now())
}

func sessionActor(id entity.UserID, role entity.UserRole, at time.Time) authz.Actor {
	return authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			Base:   entity.Base[entity.CredentialID]{ID: entity.CredentialID{4}, CreatedAt: at.Add(-24 * time.Hour)},
			UserID: id,
			Kind:   entity.CredentialKindSession,
			AuthAt: at,
		},
		Role:   role,
		Status: entity.UserStatusActive,
	}))
}

func tokenActor(id entity.UserID, scopes ...authz.Scope) authz.Actor {
	raw := make([]string, 0, len(scopes))
	for _, s := range scopes {
		raw = append(raw, string(s))
	}
	return authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			Base:   entity.Base[entity.CredentialID]{ID: entity.CredentialID{3}, CreatedAt: time.Now()},
			UserID: id,
			Kind:   entity.CredentialKindToken,
			Scopes: raw,
		},
		Role:   entity.UserRoleMember,
		Status: entity.UserStatusActive,
	}))
}

// reasonOf returns the refusal cause, or "" when the decision allowed the call.
func reasonOf(t *testing.T, err error) authz.Reason {
	t.Helper()
	if err == nil {
		return ""
	}
	var d *authz.DenialError
	if !errors.As(err, &d) {
		t.Fatalf("want *authz.DenialError, got %T: %v", err, err)
	}
	return d.Reason
}
