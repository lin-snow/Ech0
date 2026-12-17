package authz

import (
	"context"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/entity"
)

// Actor is an authenticated subject with its effective scopes. It is the only
// shape policy sees. Scopes are the account's live role scopes, intersected
// with the token grant for API tokens; the zero value is anonymous.
type Actor struct {
	identity auth.Identity
	scopes   ScopeSet
}

// NewActor derives effective scopes from an identity. This is the only place
// token and role scopes are combined.
func NewActor(identity auth.Identity) Actor {
	if !identity.Authenticated() {
		return Anonymous
	}
	live := ScopesForRole(string(identity.Role()))
	if identity.Kind() != entity.CredentialKindToken {
		return Actor{identity: identity, scopes: live}
	}
	granted := make(ScopeSet, len(identity.TokenScopes()))
	for _, scope := range identity.TokenScopes() {
		granted[Scope(scope)] = struct{}{}
	}
	return Actor{identity: identity, scopes: Intersect(granted, live)}
}

// Anonymous is the explicit zero actor.
var Anonymous = Actor{}

func (a Actor) Authenticated() bool               { return a.identity.Authenticated() }
func (a Actor) UserID() entity.UserID             { return a.identity.UserID() }
func (a Actor) Kind() entity.CredentialKind       { return a.identity.Kind() }
func (a Actor) Role() entity.UserRole             { return a.identity.Role() }
func (a Actor) Audience() string                  { return a.identity.Audience() }
func (a Actor) CredentialID() entity.CredentialID { return a.identity.CredentialID() }

// AuthenticatedAt is when the credential proved the subject's identity: login
// time for a session, mint time for a token.
func (a Actor) AuthenticatedAt() time.Time { return a.identity.AuthenticatedAt() }

// Fresh reports whether the credential authenticated inside MaxAuthAge. A
// zero timestamp is never recent: the check fails closed.
func (a Actor) Fresh() bool {
	at := a.identity.AuthenticatedAt()
	return !at.IsZero() && time.Since(at) < MaxAuthAge
}

// Scopes returns a copy so a caller cannot grant itself more authority by
// mutating the returned set.
func (a Actor) Scopes() ScopeSet { return a.scopes.Clone() }

// HasScope reports whether the actor holds one scope.
func (a Actor) HasScope(scope Scope) bool { return a.scopes.Has(scope) }

// HasAll reports whether the actor holds every listed scope.
func (a Actor) HasAll(scopes []Scope) bool { return a.scopes.HasAll(scopes) }

// ScopeList is a stable copy for transport and persistence boundaries.
func (a Actor) ScopeList() []Scope { return a.scopes.Scopes() }

// ScopeStrings returns the granted scopes in canonical wire order.
func (a Actor) ScopeStrings() []string { return a.scopes.List() }

type actorKey struct{}

func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, actor)
}

// From returns the request actor. The middleware always stores one, so the
// boolean is false only outside an HTTP request.
func From(ctx context.Context) (Actor, bool) {
	actor, ok := ctx.Value(actorKey{}).(Actor)
	return actor, ok
}

// CursorKey binds a pagination cursor to the caller's effective authority. The
// scope set is part of the key, so two grants for the same account cannot
// replay each other's cursors after one is narrowed.
func (a Actor) CursorKey() string {
	if !a.Authenticated() {
		return "anon"
	}
	key := "user:" + a.UserID().String()
	if scopes := a.ScopeStrings(); len(scopes) > 0 {
		key += ":" + strings.Join(scopes, " ")
	}
	return key
}
