package middleware

import (
	"net/http"
	"net/url"
	"strings"
)

// CORS reflects the requesting Origin so a third-party front end can call the
// public API with bearer tokens. Credentialed access stays limited to trusted
// origins — the request's own host or the configured canonical origin — so a
// cookie session is never readable by an arbitrary site. This mirrors memos:
// the browser still refuses to attach the Lax session cookie to a cross-site
// call, and the missing credentials header blocks the response as well.
func CORS(trusted string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Add("Vary", "Origin")
			origin := r.Header.Get("Origin")
			preflight := r.Method == http.MethodOptions && origin != ""
			if origin != "" && origin != "null" {
				h.Set("Access-Control-Allow-Origin", origin)
				if isTrustedOrigin(origin, r, trusted) {
					h.Set("Access-Control-Allow-Credentials", "true")
				}
				if preflight {
					h.Add("Vary", "Access-Control-Request-Method")
					h.Add("Vary", "Access-Control-Request-Headers")
					h.Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
					if requested := r.Header.Get("Access-Control-Request-Headers"); requested != "" {
						h.Set("Access-Control-Allow-Headers", requested)
					}
					h.Set("Access-Control-Max-Age", "600")
				}
				h.Set("Access-Control-Expose-Headers", "Location, Content-Range")
			}
			if preflight {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// isTrustedOrigin follows the memos rule: the request's own host, or the
// canonical origin the operator configured. Scheme matching applies only to
// the configured origin, so a TLS-terminating proxy does not break the
// first-party case.
func isTrustedOrigin(origin string, r *http.Request, trusted string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	if strings.EqualFold(parsed.Host, r.Host) {
		return true
	}
	want := strings.TrimRight(trusted, "/")
	return want != "" && sameOrigin(origin, want)
}

func sameOrigin(a, b string) bool {
	ua, err := url.Parse(a)
	if err != nil {
		return false
	}
	ub, err := url.Parse(b)
	if err != nil {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host)
}
