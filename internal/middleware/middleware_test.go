package middleware

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func quietLogs() {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestRecoverWritesInternalEnvelope(t *testing.T) {
	quietLogs()
	h := Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"code":13`) {
		t.Fatalf("body = %q, want the INTERNAL envelope", rec.Body.String())
	}
}

func TestRecoverRethrowsErrAbortHandler(t *testing.T) {
	quietLogs()
	h := Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))

	defer func() {
		if recover() == nil {
			t.Fatal("ErrAbortHandler must be rethrown for net/http to handle it")
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))
}

func TestRecoverRethrowsAfterResponseStarted(t *testing.T) {
	quietLogs()
	h := Recover(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		panic("mid-response")
	}))

	defer func() {
		if recover() == nil {
			t.Fatal("a panic after the response started must be rethrown")
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))
}

func TestRequestID(t *testing.T) {
	var got string
	h := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = RequestIDFromContext(r.Context())
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))
	if got == "" {
		t.Fatal("no request id in the context")
	}
	if rec.Header().Get("X-Request-ID") != got {
		t.Fatalf("response id %q != context id %q", rec.Header().Get("X-Request-ID"), got)
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "client-id")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if got != "client-id" || rec2.Header().Get("X-Request-ID") != "client-id" {
		t.Fatalf("incoming id must be echoed, got context %q response %q", got, rec2.Header().Get("X-Request-ID"))
	}
}

func TestChainAppliesFirstArgumentOutermost(t *testing.T) {
	var order []string
	track := func(name string) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}

	h := Chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), track("outer"), track("inner"))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	if len(order) != 2 || order[0] != "outer" || order[1] != "inner" {
		t.Fatalf("order = %v, want [outer inner]", order)
	}
}
