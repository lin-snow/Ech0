package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/lin-snow/ech0/internal/auth/authn/cimd"
)

func TestResolveCIMDClient(t *testing.T) {
	clientID := ""
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"client_id":                  clientID,
			"client_name":                "CIMD test client",
			"redirect_uris":              []string{"http://127.0.0.1:8080/callback"},
			"grant_types":                []string{"authorization_code"},
			"response_types":             []string{"code"},
			"token_endpoint_auth_method": "none",
		})
	}))
	defer server.Close()
	clientID = server.URL + "/client.json"

	s := &Server{cimd: cimd.NewResolver(cimd.Options{AllowLoopback: true, Client: server.Client()})}
	client, err := s.resolveOAuthClient(context.Background(), clientID)
	if err != nil {
		t.Fatal(err)
	}
	if client.ID != clientID || client.Name != "CIMD test client" {
		t.Fatalf("client = %+v", client)
	}
	if !client.allowsRedirect("http://127.0.0.1:9090/callback") {
		t.Fatal("loopback port change rejected")
	}
	if client.allowsRedirect("http://127.0.0.1:9090/other") {
		t.Fatal("different callback path accepted")
	}
}

func TestOAuthMetadataAdvertisesCIMD(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/.well-known/oauth-authorization-server", nil)
	rec := httptest.NewRecorder()
	(&Server{}).oauthMetadata(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"client_id_metadata_document_supported":true`) {
		t.Fatalf("metadata missing CIMD flag: %s", rec.Body.String())
	}
}

func TestResolveRejectsNonCIMDClient(t *testing.T) {
	s := &Server{cimd: cimd.NewResolver(cimd.Options{})}
	if _, err := s.resolveOAuthClient(context.Background(), "mcp_legacy"); err == nil {
		t.Fatal("non-CIMD client_id accepted")
	}
}

func TestCIMDRejectsClientSecret(t *testing.T) {
	form := url.Values{"client_secret": {"secret"}}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := req.ParseForm(); err != nil {
		t.Fatal(err)
	}
	if !rejectsClientAuthentication(req) {
		t.Fatal("CIMD client secret was accepted")
	}
}
