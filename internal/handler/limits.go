package handler

import (
	"context"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

func (h *APIHandler) limit(ctx context.Context, scope ratelimit.Scope) error {
	if h.limiter == nil {
		return nil
	}
	actor := actorFrom(ctx)
	if !actor.Authenticated() {
		return nil
	}
	decision := h.limiter.Consume(scope, actor.UserID().String(), 1)
	if !decision.Allowed {
		return apierror.RateLimited(decision.RetryAfter, decision.Metadata())
	}
	return nil
}

func (h *APIHandler) limitWrite(ctx context.Context) error {
	return h.limit(ctx, ratelimit.ScopeWriteUser)
}

func (h *APIHandler) limitWebhook(ctx context.Context) error {
	return h.limit(ctx, ratelimit.ScopeWebhookUser)
}
