package authz

import (
	"context"

	"github.com/lin-snow/ech0/internal/authn"
)

// Admit checks the non-record requirements: credential level and scopes. It
// does not inspect a resource.
func Admit(actor Actor, action Action) error {
	switch action.access {
	case AccessAuthenticated:
		if !actor.Authenticated() {
			return ErrUnauthenticated
		}
	case AccessPublic:
		// Anyone, including anonymous callers.
	case AccessSession:
		if !actor.Authenticated() {
			return ErrUnauthenticated
		}
		if actor.Kind() != authn.KindSession {
			return ErrDenied
		}
	default:
		return ErrDenied
	}
	if len(action.scopes) > 0 && !actor.scopes.HasAll(action.scopes) {
		return ErrDenied
	}
	return nil
}

// Authorize is the service policy enforcement point. It admits the action,
// then applies the optional record policy. Create and collection actions pass
// a zero Resource.
func Authorize(actor Actor, action Action, r Resource) error {
	if err := Admit(actor, action); err != nil {
		return err
	}
	if action.policy != nil {
		return action.policy(actor, r)
	}
	return nil
}

// Require is the handler boundary helper: it reads the actor from the request
// context and applies one action.
func Require(ctx context.Context, action Action) (Actor, error) {
	actor, ok := From(ctx)
	if !ok {
		return Actor{}, ErrUnauthenticated
	}
	if err := Admit(actor, action); err != nil {
		return Actor{}, err
	}
	return actor, nil
}
