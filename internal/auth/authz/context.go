package authz

import "context"

// ActorFrom returns the actor the authenticator stored on the request, or the
// anonymous zero value when the request never authenticated. Handlers use it
// for the common case; endpoints that must distinguish "no credential" from
// "credential lacks the action" call From directly.
func ActorFrom(ctx context.Context) Actor {
	actor, _ := From(ctx)
	return actor
}
