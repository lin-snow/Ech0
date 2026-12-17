package ratelimit

import (
	"context"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
)

// ChargeKey spends one unit of scope's budget for an explicit key. Public
// writes use it with the client address, because Charge is a no-op for an
// anonymous request by design.
func ChargeKey(limiter Limiter, scope Scope, key string) error {
	if limiter == nil || key == "" {
		return nil
	}
	decision := limiter.Consume(scope, key, 1)
	if !decision.Allowed {
		return apierror.RateLimited(decision.RetryAfter, decision.Metadata())
	}
	return nil
}

// Charge spends one unit of scope's budget for the authenticated caller. A nil
// limiter or an anonymous request is a no-op: per-user scopes start at
// authentication, and the pre-auth scopes charge an address instead.
func Charge(ctx context.Context, limiter Limiter, scope Scope) error {
	if limiter == nil {
		return nil
	}
	actor := authz.ActorFrom(ctx)
	if !actor.Authenticated() {
		return nil
	}
	decision := limiter.Consume(scope, actor.UserID().String(), 1)
	if !decision.Allowed {
		return apierror.RateLimited(decision.RetryAfter, decision.Metadata())
	}
	return nil
}
