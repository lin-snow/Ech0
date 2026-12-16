package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

const testAudience = "http://example.com/mcp"

func testActor(audience string, scopes ...string) authz.Actor {
	return authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			Base: entity.Base[entity.CredentialID]{
				ID: entity.CredentialID(uuid.MustParse("00000000-0000-0000-0000-000000000002")),
			},
			UserID:   entity.UserID(uuid.MustParse("00000000-0000-0000-0000-000000000001")),
			Kind:     entity.CredentialKindToken,
			Audience: audience,
			Scopes:   scopes,
		},
		Role:   entity.UserRoleMember,
		Status: entity.UserStatusActive,
	}))
}

func testCall(t *testing.T, s *Server, actor authz.Actor, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://example.com/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req = req.WithContext(authz.WithActor(req.Context(), actor))
	rec := httptest.NewRecorder()
	s.handle(rec, req)
	return rec
}

func TestToolsListIsFilteredByScopes(t *testing.T) {
	s := New(Handlers{}, nil)
	rec := testCall(t, s, testActor(testAudience, "echo:read", "user:write"),
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}

	var envelope struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v; body %s", err, rec.Body.String())
	}
	names := make(map[string]bool, len(envelope.Result.Tools))
	for _, tool := range envelope.Result.Tools {
		names[tool.Name] = true
	}

	for _, name := range []string{"echoes_search", "echoes_get", "users_me", "instance_info"} {
		if !names[name] {
			t.Fatalf("tool %q missing from %v", name, names)
		}
	}
	for _, name := range []string{"echoes_delete", "users_list", "comments_review", "webhooks_test"} {
		if names[name] {
			t.Fatalf("tool %q must stay hidden from %v", name, names)
		}
	}
}

func TestGateRejectsForeignAudience(t *testing.T) {
	s := New(Handlers{}, nil)
	rec := testCall(t, s, testActor("mcp", "echo:read"),
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body %s", rec.Code, rec.Body.String())
	}
	if challenge := rec.Header().Get("WWW-Authenticate"); !strings.Contains(challenge, `error="invalid_token"`) {
		t.Fatalf("WWW-Authenticate = %q", challenge)
	}
}

func TestGateRejectsMissingToolScope(t *testing.T) {
	s := New(Handlers{}, nil)
	rec := testCall(t, s, testActor(testAudience, "echo:read"),
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echoes_delete","arguments":{"id":"x"}}}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body %s", rec.Code, rec.Body.String())
	}
	challenge := rec.Header().Get("WWW-Authenticate")
	if !strings.Contains(challenge, `error="insufficient_scope"`) || !strings.Contains(challenge, `scope="echo:write"`) {
		t.Fatalf("WWW-Authenticate = %q", challenge)
	}
}
