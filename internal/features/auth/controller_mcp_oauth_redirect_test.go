package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAuthorizeRedirectsAnonymousToLogin(t *testing.T) {
	srv := &Server{}
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/oauth/authorize?client_id=https%3A%2F%2Fclient.example%2Fmeta&state=xyz",
		nil,
	)
	rec := httptest.NewRecorder()
	srv.oauthAuthorize(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302: %s", rec.Code, rec.Body.String())
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if location.Path != "/auth" {
		t.Fatalf("path = %q, want /auth", location.Path)
	}
	// The login page resumes exactly the authorize request that was interrupted.
	if got := location.Query().Get("redirect"); got != req.URL.RequestURI() {
		t.Fatalf("redirect = %q, want %q", got, req.URL.RequestURI())
	}
}

func TestAuthorizeDecisionRedirectResumesAsGet(t *testing.T) {
	srv := &Server{}
	form := url.Values{
		"client_id":             {"https://client.example/meta"},
		"redirect_uri":          {"https://client.example/cb"},
		"response_type":         {"code"},
		"state":                 {"xyz"},
		"scope":                 {"echo:read"},
		"code_challenge":        {"challenge"},
		"code_challenge_method": {"S256"},
		"csrf":                  {"untrusted"},
		"decision":              {"approve"},
	}
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/oauth/authorize",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.oauthAuthorizeDecision(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302: %s", rec.Code, rec.Body.String())
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := location.Query().Get("redirect"), authorizeRequestPath(form); got != want {
		t.Fatalf("redirect = %q, want %q", got, want)
	}
	// Consent-only fields are dropped; the resumed GET revalidates the rest.
	if strings.Contains(location.Query().Get("redirect"), "decision") ||
		strings.Contains(location.Query().Get("redirect"), "csrf") {
		t.Fatalf("redirect carries form-only fields: %q", location.Query().Get("redirect"))
	}
}

func TestRedirectToLoginDropsOffSiteTarget(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/oauth/authorize", nil)
	redirectToLogin(rec, req, "//evil.example/steal")

	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if got := location.Query().Get("redirect"); got != "/" {
		t.Fatalf("redirect = %q, want /", got)
	}
}

func TestOAuthRedirectRejectsUnsafeTarget(t *testing.T) {
	targets := []string{
		"javascript:alert(1)",
		"http://client.example/cb",
		"https://user@client.example/cb",
		"https://client.example/cb#fragment",
	}
	for _, target := range targets {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/oauth/authorize", nil)
		redirectOAuthError(rec, req, target, "state", "access_denied", "", "https://ech0.example")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("target %q: status = %d, want 400", target, rec.Code)
		}
		if location := rec.Header().Get("Location"); location != "" {
			t.Errorf("target %q: unexpected Location %q", target, location)
		}
	}
}
