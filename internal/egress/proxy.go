package egress

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpproxy"
)

// ProxyConfig is the resolved outbound proxy policy. HTTP and HTTPS are kept
// separate so the standard environment variables keep working; an explicit
// configuration sets both to the same URL.
type ProxyConfig struct {
	HTTPProxy     string
	HTTPSProxy    string
	NoProxy       string
	BypassPrivate bool
}

// DirectProxyConfig is the no-proxy policy.
func DirectProxyConfig() ProxyConfig { return ProxyConfig{} }

// Enabled reports whether any request can be proxied.
func (c ProxyConfig) Enabled() bool { return c.HTTPProxy != "" || c.HTTPSProxy != "" }

// EffectiveNoProxy returns the NO_PROXY value including the built-in private
// ranges when BypassPrivate is set.
func (c ProxyConfig) EffectiveNoProxy() string {
	if !c.BypassPrivate {
		return strings.TrimSpace(c.NoProxy)
	}
	parts := make([]string, 0, 8)
	if value := strings.TrimSpace(c.NoProxy); value != "" {
		parts = append(parts, value)
	}
	parts = append(parts, privateNoProxy)
	return strings.Join(parts, ",")
}

// Summary returns a log-safe proxy address. Credentials are dropped.
func (c ProxyConfig) Summary() string {
	for _, raw := range []string{c.HTTPProxy, c.HTTPSProxy} {
		if raw == "" {
			continue
		}
		u, err := parseProxyURL(raw)
		if err != nil {
			continue
		}
		u.User = nil
		return u.String()
	}
	return ""
}

// Endpoints returns the canonical host:port of every configured proxy.
func (c ProxyConfig) Endpoints() []string {
	seen := make(map[string]struct{}, 2)
	out := make([]string, 0, 2)
	for _, raw := range []string{c.HTTPProxy, c.HTTPSProxy} {
		endpoint, ok := proxyEndpoint(raw)
		if !ok {
			continue
		}
		if _, exists := seen[endpoint]; exists {
			continue
		}
		seen[endpoint] = struct{}{}
		out = append(out, endpoint)
	}
	return out
}

// BuildProxyConfig validates a single explicit proxy URL and applies separate
// credentials. User info must not be embedded in the URL.
func BuildProxyConfig(rawURL, username, password, noProxy string, bypassPrivate bool) (ProxyConfig, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ProxyConfig{}, errors.New("proxy URL is required")
	}
	if err := ValidateProxyURL(rawURL); err != nil {
		return ProxyConfig{}, err
	}
	if password != "" && username == "" {
		return ProxyConfig{}, errors.New("proxy username is required when a password is set")
	}
	u, err := parseProxyURL(rawURL)
	if err != nil {
		return ProxyConfig{}, fmt.Errorf("proxy URL: %w", err)
	}
	if username != "" {
		u.User = url.UserPassword(username, password)
	}
	proxyURL := u.String()
	return ProxyConfig{
		HTTPProxy:     proxyURL,
		HTTPSProxy:    proxyURL,
		NoProxy:       strings.TrimSpace(noProxy),
		BypassPrivate: bypassPrivate,
	}, nil
}

// InheritedProxyConfig resolves the standard HTTP(S)_PROXY variables. A
// non-empty noProxy overrides NO_PROXY; otherwise the environment value wins.
func InheritedProxyConfig(noProxy string) ProxyConfig {
	env := httpproxy.FromEnvironment()
	if strings.TrimSpace(noProxy) == "" {
		noProxy = env.NoProxy
	}
	return ProxyConfig{
		HTTPProxy:     env.HTTPProxy,
		HTTPSProxy:    env.HTTPSProxy,
		NoProxy:       strings.TrimSpace(noProxy),
		BypassPrivate: true,
	}
}

// ValidateProxyURL checks the explicit form accepted by setting.egress.
func ValidateProxyURL(rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return errors.New("proxy URL is required")
	}
	u, err := parseProxyURL(rawURL)
	if err != nil {
		return fmt.Errorf("proxy URL: %w", err)
	}
	switch u.Scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return errors.New("proxy URL scheme must be http, https, socks5, or socks5h")
	}
	if u.Hostname() == "" {
		return errors.New("proxy URL host is required")
	}
	if u.User != nil {
		return errors.New("proxy URL must not contain userinfo")
	}
	if u.Path != "" && u.Path != "/" {
		return errors.New("proxy URL must not contain a path")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return errors.New("proxy URL must not contain a query or fragment")
	}
	return nil
}

// RedactProxyURL removes credentials from a proxy URL for display.
func RedactProxyURL(rawURL string) string {
	u, err := parseProxyURL(rawURL)
	if err != nil {
		return ""
	}
	u.User = nil
	return u.String()
}

func (c ProxyConfig) proxyFunc() func(*url.URL) (*url.URL, error) {
	if !c.Enabled() {
		return nil
	}
	cfg := httpproxy.Config{
		HTTPProxy:  c.HTTPProxy,
		HTTPSProxy: c.HTTPSProxy,
		NoProxy:    c.EffectiveNoProxy(),
	}
	return cfg.ProxyFunc()
}

func proxyEndpoint(rawURL string) (string, bool) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", false
	}
	u, err := parseProxyURL(rawURL)
	if err != nil || u.Hostname() == "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return "", false
	}
	port := u.Port()
	if port == "" {
		switch scheme {
		case "https":
			port = "443"
		case "socks5", "socks5h":
			port = "1080"
		default:
			port = "80"
		}
	}
	return strings.ToLower(net.JoinHostPort(u.Hostname(), port)), true
}

func parseProxyURL(rawURL string) (*url.URL, error) {
	rawURL = strings.TrimSpace(rawURL)
	if !strings.Contains(rawURL, "://") {
		rawURL = "http://" + rawURL
	}
	return url.Parse(rawURL)
}

const privateNoProxy = "localhost,127.0.0.0/8,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,169.254.0.0/16,::1/128,fc00::/7,fe80::/10"
