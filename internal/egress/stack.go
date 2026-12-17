package egress

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Profile is one consumer's transport policy. It is comparable, so Stack can
// cache one transport per distinct profile.
type Profile struct {
	UseProxy               bool
	Guard                  bool
	MaxRedirects           int
	Timeout                time.Duration
	TLSHandshakeTimeout    time.Duration
	ResponseHeaderTimeout  time.Duration
	IdleConnTimeout        time.Duration
	MaxIdleConns           int
	MaxIdleConnsPerHost    int
	MaxResponseHeaderBytes int64
	DisableKeepAlives      bool
	DisableCompression     bool
	ForceAttemptHTTP2      bool
}

var (
	// ProfileDefault is for admin-configured APIs such as OAuth and OIDC.
	ProfileDefault = Profile{
		UseProxy:               true,
		MaxRedirects:           10,
		Timeout:                30 * time.Second,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  15 * time.Second,
		IdleConnTimeout:        90 * time.Second,
		MaxIdleConns:           100,
		MaxIdleConnsPerHost:    10,
		MaxResponseHeaderBytes: defaultMaxResponseHeaderBytes,
		ForceAttemptHTTP2:      true,
	}

	// ProfileWebhook keeps the endpoint URL untrusted enough to need the
	// guard. Redirects are not followed; a 3xx is returned to the sender.
	ProfileWebhook = Profile{
		UseProxy:               true,
		Guard:                  true,
		MaxRedirects:           0,
		Timeout:                15 * time.Second,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  8 * time.Second,
		IdleConnTimeout:        90 * time.Second,
		MaxIdleConns:           32,
		MaxIdleConnsPerHost:    8,
		MaxResponseHeaderBytes: defaultMaxResponseHeaderBytes,
		ForceAttemptHTTP2:      true,
	}

	// ProfileS3 mirrors the AWS SDK defaults: no total timeout, because large
	// objects may stream for minutes.
	ProfileS3 = Profile{
		UseProxy:               true,
		MaxRedirects:           10,
		Timeout:                0,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  30 * time.Second,
		IdleConnTimeout:        90 * time.Second,
		MaxIdleConns:           100,
		MaxIdleConnsPerHost:    10,
		MaxResponseHeaderBytes: defaultMaxResponseHeaderBytes,
		ForceAttemptHTTP2:      true,
	}

	// ProfileConnect is the instance subscription fetcher. Peers are
	// operator-chosen but untrusted, so every hop passes the guard. The small
	// pool is enough for a bounded peer list; each page is fetched once.
	ProfileConnect = Profile{
		UseProxy:               true,
		Guard:                  true,
		MaxRedirects:           3,
		Timeout:                5 * time.Second,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  4 * time.Second,
		IdleConnTimeout:        90 * time.Second,
		MaxIdleConns:           16,
		MaxIdleConnsPerHost:    4,
		MaxResponseHeaderBytes: defaultMaxResponseHeaderBytes,
		ForceAttemptHTTP2:      true,
	}

	// ProfileCIMD is the untrusted client-ID metadata fetcher: no proxy by
	// default, no redirects, and no connection reuse.
	ProfileCIMD = Profile{
		UseProxy:               false,
		Guard:                  true,
		MaxRedirects:           -1,
		Timeout:                10 * time.Second,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  5 * time.Second,
		IdleConnTimeout:        90 * time.Second,
		MaxIdleConns:           2,
		MaxIdleConnsPerHost:    2,
		MaxResponseHeaderBytes: defaultMaxResponseHeaderBytes,
		DisableKeepAlives:      true,
		DisableCompression:     true,
		ForceAttemptHTTP2:      true,
	}

	// ProfileCIMDProxied is the explicit opt-in for deployments whose CIMD
	// reachability depends on the outbound proxy.
	ProfileCIMDProxied = func() Profile {
		p := ProfileCIMD
		p.UseProxy = true
		return p
	}()
)

// Stack is one immutable proxy + guard generation. A Manager swaps whole
// stacks; a Stack never mutates after construction.
type Stack struct {
	config         ProxyConfig
	guard          *Guard
	proxyFunc      func(*url.URL) (*url.URL, error)
	proxyEndpoints map[string]struct{}

	mu         sync.Mutex
	transports map[Profile]*http.Transport
}

// NewStack builds a transport generation. The guard options are static for the
// process; only the proxy policy changes at runtime.
func NewStack(config ProxyConfig, guardOptions Options) (*Stack, error) {
	if err := validateProxyConfig(config); err != nil {
		return nil, err
	}
	endpoints := make(map[string]struct{}, 2)
	for _, endpoint := range config.Endpoints() {
		endpoints[endpoint] = struct{}{}
	}
	return &Stack{
		config:         config,
		guard:          New(guardOptions),
		proxyFunc:      config.proxyFunc(),
		proxyEndpoints: endpoints,
		transports:     make(map[Profile]*http.Transport),
	}, nil
}

// Client returns a client bound to the stack's current transport generation.
func (s *Stack) Client(profile Profile) *http.Client {
	return &http.Client{
		Transport:     s.transport(profile),
		Timeout:       profile.Timeout,
		CheckRedirect: s.redirectPolicy(profile),
	}
}

// CloseIdleConnections drops pooled connections created by this generation.
func (s *Stack) CloseIdleConnections() {
	s.mu.Lock()
	transports := make([]*http.Transport, 0, len(s.transports))
	for _, transport := range s.transports {
		transports = append(transports, transport)
	}
	s.mu.Unlock()
	for _, transport := range transports {
		transport.CloseIdleConnections()
	}
}

func (s *Stack) transport(profile Profile) *http.Transport {
	s.mu.Lock()
	defer s.mu.Unlock()
	if transport, ok := s.transports[profile]; ok {
		return transport
	}
	transport := &http.Transport{
		DialContext:            s.dialContext(profile),
		ForceAttemptHTTP2:      profile.ForceAttemptHTTP2,
		MaxIdleConns:           profile.MaxIdleConns,
		MaxIdleConnsPerHost:    profile.MaxIdleConnsPerHost,
		IdleConnTimeout:        profile.IdleConnTimeout,
		TLSHandshakeTimeout:    profile.TLSHandshakeTimeout,
		ResponseHeaderTimeout:  profile.ResponseHeaderTimeout,
		MaxResponseHeaderBytes: profile.MaxResponseHeaderBytes,
		DisableKeepAlives:      profile.DisableKeepAlives,
		DisableCompression:     profile.DisableCompression,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
	}
	if profile.UseProxy && s.proxyFunc != nil {
		transport.Proxy = func(req *http.Request) (*url.URL, error) {
			return s.proxyFunc(req.URL)
		}
	}
	s.transports[profile] = transport
	return transport
}

func (s *Stack) dialContext(profile Profile) func(context.Context, string, string) (net.Conn, error) {
	if !profile.Guard {
		return defaultDialer.DialContext
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if s.isProxyAddress(address) {
			return defaultDialer.DialContext(ctx, network, address)
		}
		return s.guard.DialContext(ctx, network, address)
	}
}

func (s *Stack) redirectPolicy(profile Profile) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		switch {
		case profile.MaxRedirects < 0:
			return fmt.Errorf("%w: redirects are not allowed", ErrInvalidURL)
		case profile.MaxRedirects == 0:
			return http.ErrUseLastResponse
		case len(via) > profile.MaxRedirects:
			return fmt.Errorf("%w: too many redirects", ErrInvalidURL)
		}
		if !profile.Guard {
			return nil
		}
		return s.guard.ValidateURL(req.Context(), req.URL.String())
	}
}

func (s *Stack) isProxyAddress(address string) bool {
	if len(s.proxyEndpoints) == 0 {
		return false
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	_, ok := s.proxyEndpoints[strings.ToLower(net.JoinHostPort(host, port))]
	return ok
}

func validateProxyConfig(config ProxyConfig) error {
	for _, raw := range []string{config.HTTPProxy, config.HTTPSProxy} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if _, ok := proxyEndpoint(raw); !ok {
			return fmt.Errorf("egress: invalid proxy URL %q", RedactProxyURL(raw))
		}
	}
	return nil
}
