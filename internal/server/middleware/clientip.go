package middleware

import (
	"net/http"

	"github.com/lin-snow/ech0/internal/clientip"
)

// ClientIP resolves the caller once and publishes the address and rate key on
// the request context.
func ClientIP(resolver *clientip.Resolver) Middleware {
	return func(next http.Handler) http.Handler {
		if resolver == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if info, ok := resolver.Resolve(r.RemoteAddr, r.Header); ok {
				r = r.WithContext(clientip.With(r.Context(), info))
			}
			next.ServeHTTP(w, r)
		})
	}
}
