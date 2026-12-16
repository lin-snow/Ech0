package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/server/middleware"
)

func okHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func TestRateLimitKeysAnonymousByClientIP(t *testing.T) {
	limiter := ratelimit.NewMemoryLimiter(
		ratelimit.Policy{ratelimit.ScopeAnonymous: {Limit: 1, Window: time.Minute}},
		100, ratelimit.Options{},
	)
	handler := middleware.RateLimit(limiter, 64)(http.HandlerFunc(okHandler))

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, request("/api/v1/echoes"))
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d", first.Code)
	}

	second := httptest.NewRecorder()
	handler.ServeHTTP(second, request("/api/v1/echoes"))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatal("429 without Retry-After")
	}
}

func TestRateLimitSkipsMediaReads(t *testing.T) {
	limiter := ratelimit.NewMemoryLimiter(
		ratelimit.Policy{ratelimit.ScopeAnonymous: {Limit: 1, Window: time.Minute}},
		100, ratelimit.Options{},
	)
	handler := middleware.RateLimit(limiter, 64)(http.HandlerFunc(okHandler))

	for i := range 2 {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, request("/api/v1/files/abc/content"))
		if rec.Code != http.StatusOK {
			t.Fatalf("media read %d status = %d, want 200", i, rec.Code)
		}
	}
}

func TestPreAuthLimitsEveryRequest(t *testing.T) {
	limiter := ratelimit.NewMemoryLimiter(
		ratelimit.Policy{ratelimit.ScopePreAuthIP: {Limit: 1, Window: time.Minute}},
		100, ratelimit.Options{},
	)
	handler := middleware.PreAuth(limiter, 64)(http.HandlerFunc(okHandler))

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, request("/api/v1/auth/login"))
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d", first.Code)
	}
	second := httptest.NewRecorder()
	handler.ServeHTTP(second, request("/api/v1/auth/login"))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", second.Code)
	}
}

func request(path string) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	r.RemoteAddr = "203.0.113.9:443"
	return r
}
