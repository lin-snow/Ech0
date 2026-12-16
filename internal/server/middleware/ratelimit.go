package middleware

import (
	"net/http"
	"strings"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

// RateLimit charges the authenticated user, or the client address for an
// anonymous request. It runs after Authenticate so an invalid credential has
// already been downgraded to anonymous.
func RateLimit(limiter ratelimit.Limiter, ipv6Prefix int) func(http.Handler) http.Handler {
	if limiter == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if skipRateLimit(r) {
				next.ServeHTTP(w, r)
				return
			}
			scope := ratelimit.ScopeAnonymous
			key := clientip.RateKeyForRequest(r, ipv6Prefix)
			if actor, ok := authz.From(r.Context()); ok && actor.Authenticated() {
				scope = ratelimit.ScopeAuthenticated
				key = actor.UserID().String()
			}
			if decision := limiter.Consume(scope, key, 1); !decision.Allowed {
				apierror.Write(w, r, apierror.RateLimited(decision.RetryAfter, decision.Metadata()))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// PreAuth caps anonymous traffic before credential lookup. It is optional;
// enabling it bounds the SQLite read an invalid bearer token causes.
func PreAuth(limiter ratelimit.Limiter, ipv6Prefix int) func(http.Handler) http.Handler {
	if limiter == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if skipRateLimit(r) {
				next.ServeHTTP(w, r)
				return
			}
			decision := limiter.Consume(
				ratelimit.ScopePreAuthIP,
				clientip.RateKeyForRequest(r, ipv6Prefix),
				1,
			)
			if !decision.Allowed {
				apierror.Write(w, r, apierror.RateLimited(decision.RetryAfter, decision.Metadata()))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// skipRateLimit keeps health, preflight, and media delivery out of the
// request budget. Media is still protected by its own per-user rules where it
// matters; the catch-all exists for API work, not for byte serving.
func skipRateLimit(r *http.Request) bool {
	if r.Method == http.MethodOptions {
		return true
	}
	switch r.URL.Path {
	case "/healthz", "/readyz", "/metrics", "/favicon.ico", "/robots.txt":
		return true
	}
	if strings.HasPrefix(r.URL.Path, "/assets/") || strings.HasPrefix(r.URL.Path, "/static/") {
		return true
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if strings.HasSuffix(r.URL.Path, "/content") &&
			(strings.HasPrefix(r.URL.Path, "/files/") || strings.HasPrefix(r.URL.Path, "/api/v1/files/")) {
			return true
		}
	}
	return false
}
