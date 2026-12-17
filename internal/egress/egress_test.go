package egress

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestValidateURLBlocksPrivateDestinations(t *testing.T) {
	guard := New(Options{})
	for _, raw := range []string{
		"http://127.0.0.1/hook",
		"http://10.1.2.3/hook",
		"http://169.254.169.254/latest/meta-data",
		"http://[::1]/hook",
		"http://0.0.0.0/hook",
		"http://100.64.0.1/hook",
	} {
		if err := guard.ValidateURL(context.Background(), raw); err == nil {
			t.Errorf("ValidateURL(%q) accepted a private destination", raw)
		}
	}
}

func TestValidateURLRejectsReservedRanges(t *testing.T) {
	guard := New(Options{})
	for _, raw := range []string{
		"http://198.18.0.1/hook",
		"http://240.0.0.1/hook",
		"http://192.0.2.1/hook",
		"http://[64:ff9b::1]/hook",
		"http://[2002::1]/hook",
		"http://[2001:db8::1]/hook",
		"http://[::2]/hook",
		"http://[::ffff:10.0.0.1]/hook",
	} {
		if err := guard.ValidateURL(context.Background(), raw); !errors.Is(err, ErrBlocked) {
			t.Errorf("ValidateURL(%q) error = %v, want ErrBlocked", raw, err)
		}
	}
}

func TestValidateURLRejectsUnsafeShapes(t *testing.T) {
	guard := New(Options{})
	for _, raw := range []string{
		"ftp://example.com/hook",
		"http://user:pass@example.com/hook",
		"http://example.com/hook#fragment",
		"http:///hook",
	} {
		if err := guard.ValidateURL(context.Background(), raw); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("ValidateURL(%q) error = %v, want ErrInvalidURL", raw, err)
		}
	}
}

func TestValidateURLRejectsMixedDNS(t *testing.T) {
	guard := New(Options{
		Resolver: staticResolver{ips: []net.IP{
			net.ParseIP("93.184.216.34"),
			net.ParseIP("10.0.0.1"),
		}},
	})
	if err := guard.ValidateURL(context.Background(), "https://example.com/hook"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("mixed DNS error = %v, want ErrBlocked", err)
	}
}

func TestValidateURLWrapsResolveError(t *testing.T) {
	guard := New(Options{Resolver: staticResolver{err: errors.New("no such host")}})
	if err := guard.ValidateURL(context.Background(), "https://example.com/hook"); !errors.Is(err, ErrResolve) {
		t.Fatalf("resolve error = %v, want ErrResolve", err)
	}
}

func TestValidateURLAllowsPrivateWhenExplicit(t *testing.T) {
	guard := New(Options{AllowPrivate: true, Resolver: staticResolver{err: errors.New("should not resolve")}})
	if err := guard.ValidateURL(context.Background(), "http://127.0.0.1:8080/hook"); err != nil {
		t.Fatalf("allowPrivate rejected loopback: %v", err)
	}
}

func TestDialContextDialsCheckedIP(t *testing.T) {
	conn, peer := net.Pipe()
	defer conn.Close()
	defer peer.Close()

	dialer := &recordingDialer{conn: conn}
	guard := New(Options{
		Resolver: staticResolver{ips: []net.IP{
			net.ParseIP("10.0.0.1"),
			net.ParseIP("93.184.216.34"),
		}},
		Dialer: dialer,
	})
	got, err := guard.DialContext(context.Background(), "tcp", "example.com:443")
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	defer got.Close()
	if dialer.address != "93.184.216.34:443" {
		t.Fatalf("dialed %q, want checked public IP", dialer.address)
	}
}

func TestDialContextRejectsAllBlocked(t *testing.T) {
	dialer := &recordingDialer{}
	guard := New(Options{
		Resolver: staticResolver{ips: []net.IP{net.ParseIP("10.0.0.1")}},
		Dialer:   dialer,
	})
	if _, err := guard.DialContext(context.Background(), "tcp", "example.com:443"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("error = %v, want ErrBlocked", err)
	}
	if dialer.called {
		t.Fatal("dialer was called for a blocked address")
	}
}

func TestClientConfiguration(t *testing.T) {
	client := New(Options{}).Client(time.Second)
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T", client.Transport)
	}
	if transport.Proxy != nil {
		t.Fatal("proxy is enabled")
	}
	if transport.TLSClientConfig == nil || transport.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatal("TLS 1.2 minimum is not configured")
	}
	if transport.MaxResponseHeaderBytes != defaultMaxResponseHeaderBytes {
		t.Fatalf("header limit = %d, want %d", transport.MaxResponseHeaderBytes, defaultMaxResponseHeaderBytes)
	}
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Redirect(w, &http.Request{}, "http://127.0.0.1:1/other", http.StatusFound)
	}))
	defer server.Close()

	client := New(Options{AllowPrivate: true}).Client(2 * time.Second)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302", resp.StatusCode)
	}
}

func TestClientFollowsConfiguredRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := New(Options{AllowPrivate: true, MaxRedirects: 1}).Client(2 * time.Second)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/start", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", resp.StatusCode)
	}
}

func TestReadBodyLimit(t *testing.T) {
	if _, err := ReadBody(strings.NewReader("12345"), 4); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("ReadBody error = %v, want ErrBodyTooLarge", err)
	}
	body, err := ReadBody(strings.NewReader("1234"), 4)
	if err != nil {
		t.Fatalf("ReadBody: %v", err)
	}
	if string(body) != "1234" {
		t.Fatalf("body = %q", body)
	}
	if body, err := ReadBody(strings.NewReader("12345"), 0); err != nil || string(body) != "12345" {
		t.Fatalf("default limit body = %q, err = %v", body, err)
	}
}

type staticResolver struct {
	ips []net.IP
	err error
}

func (r staticResolver) LookupIP(context.Context, string) ([]net.IP, error) {
	return r.ips, r.err
}

type recordingDialer struct {
	address string
	conn    net.Conn
	err     error
	called  bool
}

func (d *recordingDialer) DialContext(_ context.Context, _, address string) (net.Conn, error) {
	d.called = true
	d.address = address
	return d.conn, d.err
}
