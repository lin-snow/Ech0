package server_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/features/file"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/server"
	"github.com/lin-snow/ech0/internal/server/api"
	"github.com/lin-snow/ech0/internal/server/mcp"
	"github.com/lin-snow/ech0/internal/server/web"
	"github.com/lin-snow/ech0/internal/storage"
	"github.com/lin-snow/ech0/internal/storage/provider/mem"
)

func newRouter(t *testing.T) http.Handler {
	t.Helper()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))

	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "router.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	stg, err := storage.New(mem.New("mem"))
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	repos := repository.NewStore(database.DB())
	fileSvc := file.NewFileService(stg, repos.Files, repos.Echoes, 1<<30, 0)
	uploadSvc := file.NewUploadService(fileSvc, filepath.Join(t.TempDir(), "uploads"), file.UploadLimits{
		MaxChunkBytes: 8 << 20, SessionTTL: time.Minute,
		SessionsPerUser: 4, ReservedBytesPerUser: 4 << 30, ReservedBytesTotal: 16 << 30,
	})
	fileServer := file.NewServer(file.RouteSet{
		Files: fileSvc, Uploads: uploadSvc,
		Limits: file.Limits{MaxMultipartBytes: 64 << 20, MultipartMemoryBytes: 4 << 20, MaxChunkBytes: 8 << 20},
	}, nil)

	// Only the file routes are exercised here; the other services are nil and
	// no test request reaches them.
	handlers := api.Handlers{File: file.NewHandler(fileSvc)}
	h, err := server.NewRouter(
		handlers,
		mcp.New(mcp.Handlers{File: handlers.File}, nil),
		fileServer, nil, nil, nil, web.New(nil), nil, nil, "", server.RateLimitOptions{},
	)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	return h
}

func TestRouterRoutes(t *testing.T) {
	h := newRouter(t)

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   string
	}{
		{"health", http.MethodGet, "/healthz", http.StatusOK, "OK"},
		{"bare api prefix is not redirected", http.MethodGet, "/api", http.StatusNotFound, "NOT_FOUND"},
		{"bare files prefix", http.MethodGet, "/files", http.StatusNotFound, "NOT_FOUND"},
		{"missing asset path", http.MethodGet, "/nope.js", http.StatusNotFound, "404 page not found"},
		{"spa fallback", http.MethodGet, "/zen", http.StatusOK, "<!doctype html>"},
		{"removed echo today", http.MethodGet, "/api/v1/echo:today", http.StatusNotFound, "NOT_FOUND"},
		{"unknown gateway route", http.MethodPost, "/api/v1/nothing", http.StatusNotFound, "NOT_FOUND"},
		{"list files allows anonymous public reads", http.MethodGet, "/api/v1/files?page_size=1", http.StatusOK, `"files"`},
		{"mcp challenges anonymous callers", http.MethodPost, "/mcp", http.StatusUnauthorized, "UNAUTHENTICATED"},
		{"mcp is post only", http.MethodGet, "/mcp", http.StatusMethodNotAllowed, "Method Not Allowed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), tt.method, tt.path, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Fatalf("body = %q, want it to contain %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestMCPChallengesAnonymous(t *testing.T) {
	h := newRouter(t)

	rec := httptest.NewRecorder()
	body := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/mcp", body))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
	challenge := rec.Header().Get("WWW-Authenticate")
	if !strings.Contains(challenge, `resource_metadata="http://example.com/.well-known/oauth-protected-resource/mcp"`) {
		t.Fatalf("WWW-Authenticate = %q", challenge)
	}
}

func TestRouterSetsRequestID(t *testing.T) {
	h := newRouter(t)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil))
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("no X-Request-ID on the response")
	}
}
