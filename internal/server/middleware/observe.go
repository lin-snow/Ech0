package middleware

import (
	"net/http"

	"github.com/lin-snow/ech0/internal/auth/audit"
)

// Observe attaches the refusal recorder. It follows RequestID so a record can
// be attributed, and precedes Authenticate so the actor is on the context by
// the time a denial is written.
func Observe(sink audit.Sink) Middleware {
	return func(next http.Handler) http.Handler {
		if sink == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := audit.With(r.Context(), sink, RequestIDFromContext(r.Context()))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
