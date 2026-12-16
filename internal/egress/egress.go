// Package egress is the outbound-network policy for integrations that dial a
// user-supplied URL. It validates a URL before use and dials the checked IP
// directly, so a DNS rebind between validation and connection cannot reach a
// private address.
package egress

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Sentinel errors returned by ValidateURL, ReadBody, and DialContext.
var (
	ErrInvalidURL   = errors.New("egress: invalid url")
	ErrBlocked      = errors.New("egress: destination address is not public")
	ErrResolve      = errors.New("egress: resolve host")
	ErrBodyTooLarge = errors.New("egress: response body too large")
)

const (
	// DefaultMaxBodyBytes is the default limit used by ReadBody.
	DefaultMaxBodyBytes int64 = 1 << 20

	defaultMaxResponseHeaderBytes int64 = 16 << 10
)

// Resolver resolves a hostname. It exists so tests and alternative network
// stacks can provide deterministic answers.
type Resolver interface {
	LookupIP(ctx context.Context, host string) ([]net.IP, error)
}

// Dialer dials a checked IP address. net.Dialer satisfies it.
type Dialer interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

// Options configures a Guard. The zero value is safe: private destinations
// are blocked and redirects are not followed.
type Options struct {
	// AllowPrivate disables address filtering. It is the explicit development
	// escape hatch for ECH0_EGRESS_ALLOW_PRIVATE.
	AllowPrivate bool
	// AllowLoopback permits loopback destinations while keeping every other
	// private range blocked. CIMD uses it for loopback client IDs.
	AllowLoopback bool
	// MaxRedirects is the number of redirects a Client will follow. Zero
	// returns the redirect response instead of following it.
	MaxRedirects int
	// MaxResponseHeaderBytes limits response headers. Zero uses 16 KiB.
	MaxResponseHeaderBytes int64
	// Resolver defaults to net.DefaultResolver.
	Resolver Resolver
	// Dialer defaults to a net.Dialer with a 5s timeout and 30s keepalive.
	Dialer Dialer
}

// Guard owns one egress policy. The zero value blocks private destinations.
type Guard struct {
	allowPrivate           bool
	allowLoopback          bool
	maxRedirects           int
	maxResponseHeaderBytes int64
	resolver               Resolver
	dialer                 Dialer
}

// New returns a guard with the supplied policy.
func New(opts Options) *Guard {
	if opts.MaxRedirects < 0 {
		opts.MaxRedirects = -1
	}
	if opts.MaxResponseHeaderBytes <= 0 {
		opts.MaxResponseHeaderBytes = defaultMaxResponseHeaderBytes
	}
	return &Guard{
		allowPrivate:           opts.AllowPrivate,
		allowLoopback:          opts.AllowLoopback,
		maxRedirects:           opts.MaxRedirects,
		maxResponseHeaderBytes: opts.MaxResponseHeaderBytes,
		resolver:               opts.Resolver,
		dialer:                 opts.Dialer,
	}
}

// ValidateURL checks scheme, authority, and every resolved address. A host
// that cannot be resolved is invalid at write time rather than at delivery
// time.
func (g *Guard) ValidateURL(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidURL, err)
	}
	if scheme := strings.ToLower(u.Scheme); scheme != "http" && scheme != "https" {
		return fmt.Errorf("%w: scheme must be http or https", ErrInvalidURL)
	}
	if u.Host == "" || u.Hostname() == "" {
		return fmt.Errorf("%w: missing host", ErrInvalidURL)
	}
	if u.User != nil {
		return fmt.Errorf("%w: userinfo is not allowed", ErrInvalidURL)
	}
	if u.Fragment != "" {
		return fmt.Errorf("%w: fragment is not allowed", ErrInvalidURL)
	}
	if g.allowPrivate {
		return nil
	}
	host := u.Hostname()
	ips, err := g.lookup(ctx, host)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrResolve, err)
	}
	if slices.ContainsFunc(ips, g.blocked) {
		return fmt.Errorf("%w: %s", ErrBlocked, host)
	}
	return nil
}

// Client returns an HTTP client whose transport re-checks the resolved
// address at dial time. The caller still owns the per-attempt request
// context. Redirects follow Options.MaxRedirects; the default returns the
// redirect response without following it.
func (g *Guard) Client(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:                  nil,
			DialContext:            g.DialContext,
			ForceAttemptHTTP2:      true,
			TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
			TLSHandshakeTimeout:    5 * time.Second,
			ResponseHeaderTimeout:  8 * time.Second,
			MaxResponseHeaderBytes: g.headerLimit(),
			IdleConnTimeout:        90 * time.Second,
			MaxIdleConns:           32,
			MaxIdleConnsPerHost:    8,
		},
		CheckRedirect: g.checkRedirect,
	}
}

// DialContext resolves the destination, filters every address, and dials a
// checked IP. A hostname is never handed to the system dialer.
func (g *Guard) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("egress: split address: %w", err)
	}
	ips, err := g.lookup(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrResolve, err)
	}
	var (
		last    error
		blocked bool
	)
	for _, ip := range ips {
		if !g.allowPrivate && g.blocked(ip) {
			blocked = true
			continue
		}
		conn, err := g.dial(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	if last == nil {
		if blocked {
			return nil, fmt.Errorf("%w: %s", ErrBlocked, host)
		}
		return nil, errors.New("egress: no address")
	}
	return nil, last
}

// ReadBody reads at most limit bytes and reports ErrBodyTooLarge instead of
// silently truncating. A non-positive limit uses DefaultMaxBodyBytes.
func ReadBody(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = DefaultMaxBodyBytes
	}
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%w: limit %d bytes", ErrBodyTooLarge, limit)
	}
	return body, nil
}

func (g *Guard) checkRedirect(req *http.Request, via []*http.Request) error {
	if g.maxRedirects < 0 {
		return fmt.Errorf("%w: redirects are not allowed", ErrInvalidURL)
	}
	if g.maxRedirects == 0 {
		return http.ErrUseLastResponse
	}
	if len(via) > g.maxRedirects {
		return fmt.Errorf("%w: too many redirects", ErrInvalidURL)
	}
	return g.ValidateURL(req.Context(), req.URL.String())
}

func (g *Guard) headerLimit() int64 {
	if g.maxResponseHeaderBytes > 0 {
		return g.maxResponseHeaderBytes
	}
	return defaultMaxResponseHeaderBytes
}

func (g *Guard) lookup(ctx context.Context, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}, nil
	}
	if g.resolver != nil {
		ips, err := g.resolver.LookupIP(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, errors.New("egress: host has no addresses")
		}
		return ips, nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		ips = append(ips, addr.IP)
	}
	if len(ips) == 0 {
		return nil, errors.New("egress: host has no addresses")
	}
	return ips, nil
}

func (g *Guard) dial(ctx context.Context, network, address string) (net.Conn, error) {
	if g.dialer != nil {
		return g.dialer.DialContext(ctx, network, address)
	}
	return defaultDialer.DialContext(ctx, network, address)
}

func (g *Guard) blocked(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	if g.allowLoopback && addr.IsLoopback() {
		return false
	}
	if addr.IsLoopback() || addr.IsUnspecified() || addr.IsMulticast() {
		return true
	}
	return slices.ContainsFunc(blockedPrefixes, func(prefix netip.Prefix) bool {
		return prefix.Contains(addr)
	})
}

var defaultDialer = &net.Dialer{
	Timeout:   5 * time.Second,
	KeepAlive: 30 * time.Second,
}

// blockedPrefixes covers non-public, reserved, documentation, and transition
// ranges. netip.Addr.Unmap runs first, so IPv4-mapped inputs match IPv4
// prefixes.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),

	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("::ffff:0:0/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:2::/48"),
	netip.MustParsePrefix("2001:10::/28"),
	netip.MustParsePrefix("2001:20::/28"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
}
