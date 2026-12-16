package clientip

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestResolveIgnoresForwardingHeadersFromUntrustedPeer(t *testing.T) {
	r := NewResolver(nil, 64)
	header := http.Header{}
	header.Set("X-Forwarded-For", "1.2.3.4")
	header.Set("X-Real-IP", "5.6.7.8")

	info, ok := r.Resolve("203.0.113.9:443", header)
	if !ok {
		t.Fatal("Resolve returned !ok")
	}
	if got, want := info.Addr, netip.MustParseAddr("203.0.113.9"); got != want {
		t.Fatalf("Addr = %s, want %s", got, want)
	}
	if got, want := info.Key, "203.0.113.9/32"; got != want {
		t.Fatalf("Key = %q, want %q", got, want)
	}
}

func TestResolveWalksForwardedChainRightToLeft(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	r := NewResolver(trusted, 64)
	header := http.Header{}
	header.Set("X-Forwarded-For", "198.51.100.7, 10.2.2.2")

	info, ok := r.Resolve("10.1.1.1:1234", header)
	if !ok {
		t.Fatal("Resolve returned !ok")
	}
	if got, want := info.Addr, netip.MustParseAddr("198.51.100.7"); got != want {
		t.Fatalf("Addr = %s, want %s", got, want)
	}
}

func TestResolveFallsBackToPeerOnMalformedChain(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	r := NewResolver(trusted, 64)
	header := http.Header{}
	header.Set("X-Forwarded-For", "198.51.100.7, not-an-ip")

	info, ok := r.Resolve("10.1.1.1:1234", header)
	if !ok {
		t.Fatal("Resolve returned !ok")
	}
	if got, want := info.Addr, netip.MustParseAddr("10.1.1.1"); got != want {
		t.Fatalf("Addr = %s, want %s", got, want)
	}
}

func TestRateKeyAggregatesIPv6ByPrefix(t *testing.T) {
	addr := netip.MustParseAddr("2001:db8:abcd:1234::1")
	if got, want := RateKey(addr, 64), "2001:db8:abcd:1234::/64"; got != want {
		t.Fatalf("RateKey = %q, want %q", got, want)
	}
	if got, want := RateKey(addr, 48), "2001:db8:abcd::/48"; got != want {
		t.Fatalf("RateKey = %q, want %q", got, want)
	}
}

func TestParseTrustedProxies(t *testing.T) {
	if got, err := ParseTrustedProxies([]string{"none"}); err != nil || len(got) != 0 {
		t.Fatalf("none = %v, %v", got, err)
	}
	if _, err := ParseTrustedProxies([]string{"none", "10.0.0.0/8"}); err == nil {
		t.Fatal("expected error combining none with a CIDR")
	}
	if _, err := ParseTrustedProxies([]string{"not-a-cidr"}); err == nil {
		t.Fatal("expected error for invalid proxy")
	}
}

func TestRateKeyForRequestFallsBackToRemoteAddr(t *testing.T) {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	r.RemoteAddr = "203.0.113.9:443"
	if got, want := RateKeyForRequest(r, 64), "203.0.113.9/32"; got != want {
		t.Fatalf("RateKeyForRequest = %q, want %q", got, want)
	}
}
