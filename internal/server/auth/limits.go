package auth

import (
	"net/http"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

func (s *Server) reserve(scope ratelimit.Scope, key string) (*ratelimit.Ticket, ratelimit.Decision) {
	if s.limiter == nil {
		return nil, ratelimit.Decision{Allowed: true, Scope: scope}
	}
	return s.limiter.Reserve(scope, key, 1)
}

func (s *Server) limitIP(w http.ResponseWriter, r *http.Request, scope ratelimit.Scope) (*ratelimit.Ticket, bool) {
	ticket, decision := s.reserve(scope, clientip.RateKeyForRequest(r, s.ipv6Prefix))
	if !decision.Allowed {
		apierror.Write(w, r, apierror.RateLimited(decision.RetryAfter, decision.Metadata()))
		return nil, false
	}
	return ticket, true
}

func (s *Server) limitUser(
	w http.ResponseWriter,
	r *http.Request,
	scope ratelimit.Scope,
	key string,
) bool {
	ticket, decision := s.reserve(scope, key)
	if !decision.Allowed {
		apierror.Write(w, r, apierror.RateLimited(decision.RetryAfter, decision.Metadata()))
		return false
	}
	ticket.Cancel()
	return true
}
