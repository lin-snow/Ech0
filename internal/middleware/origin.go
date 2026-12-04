package middleware

import (
	"net/http"
	"net/url"
	"strings"
)

// OriginCheck protects cookie-authenticated unsafe requests. SameSite=Lax is
// the first line; this is the second. A non-browser client without Origin is
// allowed (it cannot ride a browser's cookie).
func OriginCheck(allowed string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}
			want := strings.TrimRight(allowed, "/")
			if want == "" {
				scheme := "http"
				if r.TLS != nil {
					scheme = "https"
				}
				want = scheme + "://" + r.Host
			}
			if !sameOrigin(origin, want) {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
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
