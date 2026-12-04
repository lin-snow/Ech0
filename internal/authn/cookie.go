package authn

import (
	"net/http"
	"strings"
	"time"
)

const SessionCookieName = "ech0_session"

const SessionTTL = 30 * 24 * time.Hour

// Cookie owns the one browser credential. There is no JS-readable token and no
// refresh cookie; rotation would be an UPDATE, not a second credential.
type Cookie struct {
	Name string
}

func NewCookie() Cookie { return Cookie{Name: SessionCookieName} }

func (c Cookie) name() string {
	if c.Name == "" {
		return SessionCookieName
	}
	return c.Name
}

func (c Cookie) Set(w http.ResponseWriter, r *http.Request, secret string) {
	http.SetCookie(w, &http.Cookie{
		Name:     c.name(),
		Value:    secret,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(SessionTTL),
		MaxAge:   int(SessionTTL / time.Second),
	})
}

func (c Cookie) Clear(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     c.name(),
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
}

func (c Cookie) Read(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(c.name())
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return cookie.Value, true
}

func (c Cookie) Present(r *http.Request) bool {
	_, ok := c.Read(r)
	return ok
}

func secureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
