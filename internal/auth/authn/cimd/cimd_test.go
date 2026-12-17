package cimd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateClientIDURL(t *testing.T) {
	valid := []string{
		"https://app.example.com/client.json",
		"https://app.example.com:8443/oauth/client.json?version=1",
	}
	invalid := []string{
		"http://app.example.com/client.json",
		"https://app.example.com/",
		"https://app.example.com",
		"https://user@app.example.com/client.json",
		"https://app.example.com/client.json#fragment",
		"https://app.example.com/a/../client.json",
	}
	for _, raw := range valid {
		if err := validateClientIDURL(raw); err != nil {
			t.Errorf("valid %q: %v", raw, err)
		}
	}
	for _, raw := range invalid {
		if err := validateClientIDURL(raw); err == nil {
			t.Errorf("invalid %q accepted", raw)
		}
	}
}

func TestValidateRedirectURI(t *testing.T) {
	valid := []string{
		"https://client.example/cb",
		"http://127.0.0.1:8080/cb",
		"http://localhost:8080/cb",
	}
	invalid := []string{
		"/relative",
		"javascript:alert(1)",
		"http://client.example/cb",
		"https://user@client.example/cb",
		"https://client.example/cb#fragment",
	}
	for _, raw := range valid {
		if err := ValidateRedirectURI(raw); err != nil {
			t.Errorf("valid %q: %v", raw, err)
		}
	}
	for _, raw := range invalid {
		if err := ValidateRedirectURI(raw); err == nil {
			t.Errorf("invalid %q accepted", raw)
		}
	}
}

func TestResolveClientMetadata(t *testing.T) {
	var document map[string]any
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(document)
	}))
	defer server.Close()

	clientID := server.URL + "/client.json"
	document = map[string]any{
		"client_id":                  clientID,
		"client_name":                "Example MCP Client",
		"redirect_uris":              []string{"http://127.0.0.1:8080/callback"},
		"grant_types":                []string{"authorization_code"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	}
	resolver := NewResolver(Options{AllowLoopback: true, Client: server.Client()})
	metadata, err := resolver.Resolve(context.Background(), clientID)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.ClientName != "Example MCP Client" {
		t.Fatalf("metadata = %+v", metadata)
	}
	if !metadata.AllowsRedirect("http://127.0.0.1:9090/callback") {
		t.Fatal("loopback port change was rejected")
	}
	if metadata.AllowsRedirect("http://127.0.0.1:9090/other") {
		t.Fatal("different path was accepted")
	}
}

func TestResolveRejectsMismatchAndOversize(t *testing.T) {
	clientID := ""
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/large" {
			_, _ = w.Write([]byte(`{"client_id":"` + clientID + `","client_name":"x","redirect_uris":["http://127.0.0.1/cb"],"grant_types":["authorization_code"],"response_types":["code"],"pad":"` + strings.Repeat("x", maxDocumentBytes) + `"}`))
			return
		}
		_, _ = w.Write([]byte(`{"client_id":"https://wrong.example/client.json","client_name":"x","redirect_uris":["http://127.0.0.1/cb"],"grant_types":["authorization_code"],"response_types":["code"]}`))
	}))
	defer server.Close()
	clientID = server.URL + "/client.json"

	resolver := NewResolver(Options{AllowLoopback: true, Client: server.Client()})
	if _, err := resolver.Resolve(context.Background(), clientID); err == nil {
		t.Fatal("client_id mismatch accepted")
	}
	if _, err := resolver.Resolve(context.Background(), server.URL+"/large"); err == nil {
		t.Fatal("oversized document accepted")
	}
}
