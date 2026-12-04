package authz

import (
	"context"

	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/entity"
)

// Actor is an authenticated subject with its effective scopes. It is the only
// shape policy sees. Scopes are the account's live role scopes, intersected
// with the token grant for API tokens; the zero value is anonymous.
type Actor struct {
	identity authn.Identity
	scopes   ScopeSet
}

// NewActor derives effective scopes from an identity. This is the only place
// token and role scopes are combined.
func NewActor(identity authn.Identity) Actor {
	live := ScopesForRole(string(identity.Role()))
	if identity.Kind() != authn.KindToken {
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

func (a Actor) Identity() authn.Identity          { return a.identity }
func (a Actor) Authenticated() bool               { return a.identity.Authenticated() }
func (a Actor) UserID() entity.UserID             { return a.identity.UserID() }
func (a Actor) Kind() authn.Kind                  { return a.identity.Kind() }
func (a Actor) Role() entity.UserRole             { return a.identity.Role() }
func (a Actor) Status() entity.UserStatus         { return a.identity.Status() }
func (a Actor) Audience() string                  { return a.identity.Audience() }
func (a Actor) CredentialID() entity.CredentialID { return a.identity.CredentialID() }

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
