package files

import (
	"net/http"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

func (h *Handler) limitUpload(
	w http.ResponseWriter,
	r *http.Request,
	actor authz.Actor,
) (*ratelimit.Ticket, bool) {
	return h.limitUser(w, r, ratelimit.ScopeUploadUser, actor)
}

func (h *Handler) limitUser(
	w http.ResponseWriter,
	r *http.Request,
	scope ratelimit.Scope,
	actor authz.Actor,
) (*ratelimit.Ticket, bool) {
	if h.limiter == nil || !actor.Authenticated() {
		return nil, true
	}
	ticket, decision := h.limiter.Reserve(
		scope,
		actor.UserID().String(),
		1,
	)
	if !decision.Allowed {
		apierror.Write(w, r, apierror.RateLimited(decision.RetryAfter, decision.Metadata()))
		return nil, false
	}
	return ticket, true
}
