package middleware

import (
	"net/http"
	"strings"
)

// NoStore marks responses under the given path prefixes as uncacheable. It
// sets the header before the handler runs, so success and error responses
// share the policy.
func NoStore(prefixes ...string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, prefix := range prefixes {
				if strings.HasPrefix(r.URL.Path, prefix) {
					w.Header().Set("Cache-Control", "no-store")
					break
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
