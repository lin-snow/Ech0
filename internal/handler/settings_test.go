package handler_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/handler"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/secret"
	"github.com/lin-snow/ech0/internal/server/api"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/setting"
)

func newSettingsAPI(t *testing.T) http.Handler {
	t.Helper()
	ctx := context.Background()
	database, err := db.Open(ctx, db.Config{Path: filepath.Join(t.TempDir(), "settings.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	registry, err := setting.DefaultRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	cipher, err := secret.LoadOrCreate(secret.Config{Key: base64.RawStdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))})
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	settings := service.NewSettingService(registry, setting.NewCodec(cipher), repository.NewSettings(database.DB()), service.SettingOptions{})
	h := handler.NewAPIHandler(service.NewAPIService(settings, nil), nil)
	mux := http.NewServeMux()
	if err := api.New(h).Register(mux); err != nil {
		t.Fatalf("api: %v", err)
	}
	owner := authz.NewActor(authn.NewIdentity(entity.UserID{1}, authn.KindSession, entity.UserRoleOwner, entity.UserStatusActive, "web", entity.CredentialID{}, nil))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next := mux
		next.ServeHTTP(w, r.WithContext(authz.WithActor(r.Context(), owner)))
	})
}

func settingsRequest(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), method, path, reader))
	return rec
}

func TestSettingsGateway(t *testing.T) {
	h := newSettingsAPI(t)

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{"public", http.MethodGet, "/api/v1/settings:public", "", http.StatusOK, `"siteTitle":"Ech0"`},
		{"get group", http.MethodGet, "/api/v1/settings/system", "", http.StatusOK, `"key":"setting.system"`},
		{"get full key", http.MethodGet, "/api/v1/settings/setting.storage", "", http.StatusOK, `"key":"setting.storage"`},
		{"patch group", http.MethodPatch, "/api/v1/settings/system", `{"site_title":"Gateway"}`, http.StatusOK, `"site_title":"Gateway"`},
		{"reconcile", http.MethodPost, "/api/v1/settings/system/reconcile", "", http.StatusOK, `"status":"applied"`},
		{"unknown group", http.MethodGet, "/api/v1/settings/nope", "", http.StatusNotFound, `"SETTING_NOT_FOUND"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := settingsRequest(t, h, tt.method, tt.path, tt.body)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Fatalf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestSettingsGatewaySecretClear(t *testing.T) {
	h := newSettingsAPI(t)

	rec := settingsRequest(t, h, http.MethodPatch, "/api/v1/settings/storage", `{"secret_key":"s3cr3t"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"hasSecret":true`) {
		t.Fatalf("set secret: status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = settingsRequest(t, h, http.MethodPatch, "/api/v1/settings/storage?clear_secret=true", `{"bucket":"bucket"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"hasSecret":false`) {
		t.Fatalf("clear secret: status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
