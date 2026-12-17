package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/server/middleware"
	"github.com/lin-snow/ech0/internal/visitor"
)

const visitorCookie = "ech0_visitor"

func TestVisitorMintsForAnonymousAPIRequests(t *testing.T) {
	signer := visitor.New([]byte("test-signing-key"))
	var seen string
	var ok bool
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen, ok = visitor.KeyFromContext(r.Context())
	})
	handler := middleware.Visitor(signer)(next)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/echoes", nil)
	handler.ServeHTTP(rec, req)

	if !ok || seen == "" {
		t.Fatal("anonymous API request carried no visitor key")
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != visitorCookie || !cookies[0].HttpOnly {
		t.Fatalf("cookies = %+v", cookies)
	}
	id, valid := signer.Verify(cookies[0].Value)
	if !valid || visitor.Key(id) != seen {
		t.Fatalf("cookie does not match the context key: %q", cookies[0].Value)
	}

	// The same browser must keep the same key on the next request.
	seen = ""
	req = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/echoes", nil)
	req.AddCookie(cookies[0])
	handler.ServeHTTP(httptest.NewRecorder(), req)
	if !ok || visitor.Key(id) != seen {
		t.Fatalf("stable key = %q, want %q", seen, visitor.Key(id))
	}
}

func TestVisitorSkipsMembersAndNonAPIPaths(t *testing.T) {
	signer := visitor.New([]byte("test-signing-key"))
	credential := entity.Credential{
		UserID: entity.UserID(uuid.NewV7()),
		Kind:   entity.CredentialKindSession,
		AuthAt: time.Now(),
	}
	identity := auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: credential,
		Role:       entity.UserRoleMember,
		Status:     entity.UserStatusActive,
	})
	actor := authz.NewActor(identity)

	cases := []struct {
		name    string
		method  string
		path    string
		session bool
	}{
		{"member", http.MethodGet, "/api/v1/echoes", true},
		{"asset", http.MethodGet, "/assets/app.js", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var seen string
			next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				seen, _ = visitor.KeyFromContext(r.Context())
			})
			rec := httptest.NewRecorder()
			ctx := context.Background()
			if tc.session {
				ctx = authz.WithActor(ctx, actor)
			}
			req := httptest.NewRequestWithContext(ctx, tc.method, tc.path, nil)
			middleware.Visitor(signer)(next).ServeHTTP(rec, req)
			if seen != "" || len(rec.Result().Cookies()) != 0 {
				t.Fatalf("key = %q, cookies = %+v", seen, rec.Result().Cookies())
			}
		})
	}
}
