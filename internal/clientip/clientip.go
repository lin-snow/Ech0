// Package clientip resolves the caller address and the key used for rate
// limiting. A forwarding header is trusted only when the direct peer is a
// configured proxy; otherwise the peer address is the client.
package clientip

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// Info is the resolved client for one request. Addr is the exact peer as
// resolved; Key is the aggregation key the limiter stores.
type Info struct {
	Addr netip.Addr
	Key  string
}

type contextKey struct{}

// With stores the resolved client in ctx.
func With(ctx context.Context, info Info) context.Context {
	return context.WithValue(ctx, contextKey{}, info)
}

// FromContext returns the exact client address.
func FromContext(ctx context.Context) (netip.Addr, bool) {
	info, ok := ctx.Value(contextKey{}).(Info)
	return info.Addr, ok
}

// RateKeyFromContext returns the aggregation key resolved by Middleware.
func RateKeyFromContext(ctx context.Context) (string, bool) {
	info, ok := ctx.Value(contextKey{}).(Info)
	return info.Key, ok && info.Key != ""
}

// ParseTrustedProxies parses the configured proxy list. Empty means the
// private ranges; the keywords "private" and "none" expand or disable them.
func ParseTrustedProxies(values []string) ([]netip.Prefix, error) {
	var items []string
	for _, raw := range values {
		for item := range strings.SplitSeq(raw, ",") {
			if item = strings.TrimSpace(item); item != "" {
				items = append(items, item)
			}
		}
	}
	if len(items) == 0 {
		return privatePrefixes(), nil
	}
	if len(items) == 1 && strings.EqualFold(items[0], "none") {
		return nil, nil
	}

	seen := make(map[netip.Prefix]struct{})
	out := make([]netip.Prefix, 0, len(items))
	add := func(prefix netip.Prefix) {
		prefix = prefix.Masked()
		if _, ok := seen[prefix]; ok {
			return
		}
		seen[prefix] = struct{}{}
		out = append(out, prefix)
	}

	for _, item := range items {
		switch {
		case strings.EqualFold(item, "none"):
			return nil, fmt.Errorf("clientip: %q cannot be combined with other trusted proxies", item)
		case strings.EqualFold(item, "private"):
			for _, prefix := range privatePrefixes() {
				add(prefix)
			}
		default:
			if prefix, err := netip.ParsePrefix(item); err == nil {
				add(prefix)
				continue
			}
			addr, err := netip.ParseAddr(item)
			if err != nil {
				return nil, fmt.Errorf("clientip: invalid trusted proxy %q", item)
			}
			addr = addr.Unmap()
			bits := 128
			if addr.Is4() {
				bits = 32
			}
			add(netip.PrefixFrom(addr, bits))
		}
	}
	return out, nil
}

func privatePrefixes() []netip.Prefix {
	return []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("fc00::/7"),
		netip.MustParsePrefix("fe80::/10"),
	}
}

// Resolver resolves clients under one trusted-proxy policy.
type Resolver struct {
	trusted    []netip.Prefix
	ipv6Prefix int
}

// NewResolver builds a resolver. An invalid IPv6 prefix falls back to /64.
func NewResolver(trusted []netip.Prefix, ipv6Prefix int) *Resolver {
	if ipv6Prefix < 1 || ipv6Prefix > 128 {
		ipv6Prefix = 64
	}
	return &Resolver{trusted: trusted, ipv6Prefix: ipv6Prefix}
}

// Middleware stores the resolved client on the request context.
func (r *Resolver) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if info, ok := r.Resolve(req.RemoteAddr, req.Header); ok {
			req = req.WithContext(With(req.Context(), info))
		}
		next.ServeHTTP(w, req)
	})
}

// Resolve computes the client from the peer and forwarding headers.
func (r *Resolver) Resolve(remote string, header http.Header) (Info, bool) {
	peer, ok := parseRemote(remote)
	if !ok {
		return Info{}, false
	}
	client := peer
	if r.isTrusted(peer) {
		client = r.forwardedClient(header, peer)
	}
	return Info{Addr: client, Key: RateKey(client, r.ipv6Prefix)}, true
}

func (r *Resolver) forwardedClient(header http.Header, peer netip.Addr) netip.Addr {
	values := header.Values("X-Forwarded-For")
	if len(values) > 0 {
		parts := strings.Split(strings.Join(values, ","), ",")
		parsed := make([]netip.Addr, 0, len(parts))
		for _, part := range parts {
			addr, err := netip.ParseAddr(strings.TrimSpace(part))
			if err != nil {
				return peer
			}
			parsed = append(parsed, addr.Unmap())
		}
		for _, addr := range slices.Backward(parsed) {
			if !r.isTrusted(addr) {
				return addr
			}
		}
		// Every hop is a trusted proxy. The leftmost entry is the furthest
		// address the chain names.
		return parsed[0]
	}
	if raw := strings.TrimSpace(header.Get("X-Real-IP")); raw != "" {
		if addr, err := netip.ParseAddr(raw); err == nil {
			return addr.Unmap()
		}
	}
	return peer
}

func (r *Resolver) isTrusted(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, prefix := range r.trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// RateKey aggregates one address: IPv4 is exact, IPv6 is the configured
// prefix (default /64) so one subscriber cannot rotate hosts for free.
func RateKey(addr netip.Addr, ipv6Prefix int) string {
	if !addr.IsValid() {
		return ""
	}
	addr = addr.Unmap()
	if addr.Is4() {
		prefix, _ := addr.Prefix(32)
		return prefix.Masked().String()
	}
	if ipv6Prefix < 1 || ipv6Prefix > 128 {
		ipv6Prefix = 64
	}
	prefix, err := addr.Prefix(ipv6Prefix)
	if err != nil {
		return addr.String()
	}
	return prefix.Masked().String()
}

// RateKeyForRequest returns the key resolved by Middleware, falling back to
// RemoteAddr for handlers called outside the router.
func RateKeyForRequest(r *http.Request, ipv6Prefix int) string {
	if key, ok := RateKeyFromContext(r.Context()); ok {
		return key
	}
	if addr, ok := parseRemote(r.RemoteAddr); ok {
		return RateKey(addr, ipv6Prefix)
	}
	if r.RemoteAddr != "" {
		return "remote:" + r.RemoteAddr
	}
	return "unknown"
}

func parseRemote(remote string) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	addr, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}
