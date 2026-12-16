package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/visitor"
)

const (
	visitorCookie = "ech0_visitor"
	visitorTTL    = 365 * 24 * time.Hour
	apiPathPrefix = "/api/"
)

// Visitor gives every anonymous API caller a stable derived key. An
// authenticated request wins: the cookie is ignored, never merged, and no key
// is stored, so a member can never act as the browser's Visitor.
func Visitor(signer *visitor.Signer) Middleware {
	return func(next http.Handler) http.Handler {
		if signer == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if authz.ActorFrom(r.Context()).Authenticated() {
				next.ServeHTTP(w, r)
				return
			}
			if !strings.HasPrefix(r.URL.Path, apiPathPrefix) {
				next.ServeHTTP(w, r)
				return
			}
			id, ok := visitorID(r, signer)
			if !ok {
				id = visitor.NewID()
				writeVisitorCookie(w, r, signer.Sign(id))
			}
			next.ServeHTTP(w, r.WithContext(visitor.WithKey(r.Context(), visitor.Key(id))))
		})
	}
}

func visitorID(r *http.Request, signer *visitor.Signer) (string, bool) {
	cookie, err := r.Cookie(visitorCookie)
	if err != nil {
		return "", false
	}
	return signer.Verify(cookie.Value)
}

func writeVisitorCookie(w http.ResponseWriter, r *http.Request, value string) {
	http.SetCookie(w, &http.Cookie{
		Name:     visitorCookie,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(visitorTTL),
		MaxAge:   int(visitorTTL / time.Second),
	})
}

func secureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
