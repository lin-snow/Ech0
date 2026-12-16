package egress

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func newTarget(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	t.Cleanup(server.Close)
	return server
}

func newProxy(t *testing.T, wantAuth string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if wantAuth != "" && r.Header.Get("Proxy-Authorization") != wantAuth {
			http.Error(w, "missing proxy auth", http.StatusProxyAuthRequired)
			return
		}
		_, _ = io.WriteString(w, "proxied")
	}))
	t.Cleanup(server.Close)
	return server, &hits
}

func get(t *testing.T, client *http.Client, rawURL string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatalf("new GET %s: %v", rawURL, err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("GET %s: %v", rawURL, err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	_, _ = io.Copy(io.Discard, response.Body)
	return response.StatusCode
}

func mustProxy(t *testing.T, raw, username, password string) ProxyConfig {
	t.Helper()
	config, err := BuildProxyConfig(raw, username, password, "", false)
	if err != nil {
		t.Fatalf("BuildProxyConfig: %v", err)
	}
	return config
}

func TestManagerSwapsProxyForExistingClient(t *testing.T) {
	const target = "http://example.invalid/resource"
	proxyA, hitsA := newProxy(t, "")
	proxyB, hitsB := newProxy(t, "")

	manager, err := NewManager(mustProxy(t, proxyA.URL, "", ""), Options{AllowPrivate: true})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = manager.Close() })

	client := manager.Client(ProfileDefault)
	get(t, client, target)
	if got := hitsA.Load(); got != 1 {
		t.Fatalf("proxy A hits = %d, want 1", got)
	}

	if err := manager.Replace(mustProxy(t, proxyB.URL, "", "")); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	get(t, client, target)
	if got := hitsA.Load(); got != 1 {
		t.Fatalf("proxy A hits after replace = %d, want 1", got)
	}
	if got := hitsB.Load(); got != 1 {
		t.Fatalf("proxy B hits = %d, want 1", got)
	}
}

func TestManagerProxyCredentials(t *testing.T) {
	const target = "http://example.invalid/resource"
	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:pass"))
	proxy, hits := newProxy(t, auth)

	manager, err := NewManager(mustProxy(t, proxy.URL, "user", "pass"), Options{AllowPrivate: true})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = manager.Close() })

	status := get(t, manager.Client(ProfileDefault), target)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if hits.Load() != 1 {
		t.Fatalf("proxy hits = %d, want 1", hits.Load())
	}
}

func TestCIMDDirectProfileIgnoresProxy(t *testing.T) {
	target := newTarget(t)
	proxy, hits := newProxy(t, "")

	manager, err := NewManager(mustProxy(t, proxy.URL, "", ""), Options{AllowPrivate: true})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = manager.Close() })

	status := get(t, manager.Client(ProfileCIMD), target.URL)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if hits.Load() != 0 {
		t.Fatalf("proxy hits = %d, want 0", hits.Load())
	}
}

func TestCIMDProfileRejectsRedirect(t *testing.T) {
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/next", http.StatusFound)
	}))
	t.Cleanup(redirect.Close)

	manager, err := NewManager(DirectProxyConfig(), Options{AllowPrivate: true})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = manager.Close() })

	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, redirect.URL, nil)
	if err != nil {
		t.Fatalf("new GET %s: %v", redirect.URL, err)
	}
	response, err := manager.Client(ProfileCIMD).Do(request)
	if response != nil {
		_ = response.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "redirects are not allowed") {
		t.Fatalf("Get error = %v, want redirect rejection", err)
	}
}

func TestWebhookProfileDoesNotFollowRedirect(t *testing.T) {
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/next", http.StatusFound)
	}))
	t.Cleanup(redirect.Close)

	manager, err := NewManager(DirectProxyConfig(), Options{AllowPrivate: true})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = manager.Close() })

	status := get(t, manager.Client(ProfileWebhook), redirect.URL)
	if status != http.StatusFound {
		t.Fatalf("status = %d, want 302", status)
	}
}

func TestManagerReplaceKeepsOldStackOnInvalidConfig(t *testing.T) {
	const target = "http://example.invalid/resource"
	proxy, hits := newProxy(t, "")

	manager, err := NewManager(mustProxy(t, proxy.URL, "", ""), Options{AllowPrivate: true})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = manager.Close() })

	client := manager.Client(ProfileDefault)
	if err := manager.Replace(ProxyConfig{HTTPProxy: "http://%zz"}); err == nil {
		t.Fatal("Replace accepted an invalid proxy")
	}
	get(t, client, target)
	if got := hits.Load(); got != 1 {
		t.Fatalf("old proxy hits = %d, want 1", got)
	}
}

func TestBuildProxyConfigValidation(t *testing.T) {
	if _, err := BuildProxyConfig("", "", "", "", false); err == nil {
		t.Fatal("BuildProxyConfig accepted an empty URL")
	}
	if _, err := BuildProxyConfig("http://proxy:8080", "", "pass", "", false); err == nil {
		t.Fatal("BuildProxyConfig accepted a password without username")
	}
	if _, err := BuildProxyConfig("ftp://proxy:8080", "", "", "", false); err == nil {
		t.Fatal("BuildProxyConfig accepted an unsupported scheme")
	}
	if _, err := BuildProxyConfig("http://user:pass@proxy:8080", "", "", "", false); err == nil {
		t.Fatal("BuildProxyConfig accepted userinfo in the URL")
	}
	config, err := BuildProxyConfig("socks5://proxy:1080", "user", "pass", "", true)
	if err != nil {
		t.Fatalf("BuildProxyConfig: %v", err)
	}
	if config.Summary() != "socks5://proxy:1080" {
		t.Fatalf("Summary = %q, want socks5://proxy:1080", config.Summary())
	}
	if config.EffectiveNoProxy() == "" {
		t.Fatal("EffectiveNoProxy is empty")
	}
}

func TestProxyConfigAcceptsSchemeLessAddress(t *testing.T) {
	config := ProxyConfig{
		HTTPProxy:     "127.0.0.1:7890",
		HTTPSProxy:    "127.0.0.1:7890",
		BypassPrivate: true,
	}
	if config.Summary() != "http://127.0.0.1:7890" {
		t.Fatalf("Summary = %q, want http://127.0.0.1:7890", config.Summary())
	}
	endpoints := config.Endpoints()
	if len(endpoints) != 1 || endpoints[0] != "127.0.0.1:7890" {
		t.Fatalf("Endpoints = %v, want [127.0.0.1:7890]", endpoints)
	}
	if _, err := NewStack(config, Options{}); err != nil {
		t.Fatalf("NewStack rejected a scheme-less proxy: %v", err)
	}
	if _, err := NewStack(ProxyConfig{HTTPProxy: "ftp://127.0.0.1:21"}, Options{}); err == nil {
		t.Fatal("NewStack accepted an unsupported proxy scheme")
	}
	if got := RedactProxyURL("user:pass@127.0.0.1:7890"); got != "http://127.0.0.1:7890" {
		t.Fatalf("RedactProxyURL = %q, want http://127.0.0.1:7890", got)
	}
	built, err := BuildProxyConfig("127.0.0.1:7890", "", "", "", false)
	if err != nil {
		t.Fatalf("BuildProxyConfig rejected a scheme-less proxy: %v", err)
	}
	if built.HTTPProxy != "http://127.0.0.1:7890" {
		t.Fatalf("BuildProxyConfig normalized to %q, want http://127.0.0.1:7890", built.HTTPProxy)
	}
}

func TestManagerValidateURL(t *testing.T) {
	manager, err := NewManager(DirectProxyConfig(), Options{})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = manager.Close() })

	if err := manager.ValidateURL(context.Background(), "http://127.0.0.1/hook"); err == nil {
		t.Fatal("ValidateURL accepted a loopback destination")
	}
}
