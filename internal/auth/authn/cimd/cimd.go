// Package cimd resolves OAuth Client ID Metadata Documents.
//
// A Client Identifier URL is an HTTPS URL used directly as an OAuth client_id.
// The authorization server fetches the JSON document at that URL and treats its
// registered redirect URIs and grant metadata as the client registration.
//
// The resolver is deliberately small: no redirects, no proxies, a 5 KiB body
// limit, and a dialer that refuses special-use addresses. That is the SSRF
// boundary required by draft-ietf-oauth-client-id-metadata-document.
package cimd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxDocumentBytes = 5 << 10
	defaultCacheTTL  = 5 * time.Minute
	minCacheTTL      = time.Minute
	maxCacheTTL      = time.Hour
)

var (
	ErrInvalidClient = errors.New("invalid client")
	ErrUnavailable   = errors.New("client metadata unavailable")
)

// Metadata is the subset of a Client ID Metadata Document this server uses.
type Metadata struct {
	ClientID                 string
	ClientName               string
	RedirectURIs             []string
	GrantTypes               []string
	ResponseTypes            []string
	TokenEndpointAuthMethods []string
	TokenEndpointAuthMethod  string
	Scope                    string
}

// AllowsRedirect reports whether redirectURI is registered, with the RFC 9700
// loopback-port exception.
func (m Metadata) AllowsRedirect(redirectURI string) bool {
	for _, registered := range m.RedirectURIs {
		if registered == redirectURI {
			return true
		}
		if loopbackRedirectMatch(registered, redirectURI) {
			return true
		}
	}
	return false
}

// IsClientIDURL reports whether raw is shaped like a CIMD client identifier.
// The URL is still validated by Resolve; a malformed https URL is rejected there.
func IsClientIDURL(raw string) bool {
	return strings.HasPrefix(strings.ToLower(raw), "https://")
}

type document struct {
	ClientID                 string   `json:"client_id"`
	ClientName               string   `json:"client_name"`
	RedirectURIs             []string `json:"redirect_uris"`
	GrantTypes               []string `json:"grant_types"`
	ResponseTypes            []string `json:"response_types"`
	TokenEndpointAuthMethod  string   `json:"token_endpoint_auth_method"`
	TokenEndpointAuthMethods []string `json:"token_endpoint_auth_methods_supported"`
	Scope                    string   `json:"scope"`
}

type Options struct {
	// AllowLoopback permits loopback destinations. It is for tests and
	// development only; production must leave it false.
	AllowLoopback bool
	// Client is an optional HTTP client, primarily for tests.
	Client *http.Client
	Now    func() time.Time
}

type Resolver struct {
	client        *http.Client
	allowLoopback bool
	now           func() time.Time

	mu    sync.Mutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	metadata Metadata
	expires  time.Time
}

func NewResolver(opts Options) *Resolver {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	client := opts.Client
	if client == nil {
		client = secureClient(opts.AllowLoopback)
	}
	if client.Timeout == 0 {
		client.Timeout = 10 * time.Second
	}
	if client.CheckRedirect == nil {
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return errors.New("client metadata redirects are not allowed")
		}
	}
	return &Resolver{
		client:        client,
		allowLoopback: opts.AllowLoopback,
		now:           now,
		cache:         make(map[string]cacheEntry),
	}
}

// Resolve fetches and validates the Client ID Metadata Document at rawURL.
func (r *Resolver) Resolve(ctx context.Context, rawURL string) (Metadata, error) {
	if err := validateClientIDURL(rawURL); err != nil {
		return Metadata{}, err
	}
	if cached, ok := r.lookup(rawURL); ok {
		return cached, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Metadata{}, ErrInvalidClient
	}
	req.Header.Set("Accept", "application/json")
	// CIMD must fetch the client's chosen HTTPS URL. The transport only dials
	// vetted addresses and refuses redirects; CodeQL cannot see that policy
	// through the custom dialer.
	// codeql[go/request-forgery]
	resp, err := r.client.Do(req)
	if err != nil {
		return Metadata{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Metadata{}, fmt.Errorf("%w: status %d", ErrInvalidClient, resp.StatusCode)
	}
	if !jsonContentType(resp.Header.Get("Content-Type")) {
		return Metadata{}, fmt.Errorf("%w: content type is not JSON", ErrInvalidClient)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocumentBytes+1))
	if err != nil {
		return Metadata{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if len(body) > maxDocumentBytes {
		return Metadata{}, fmt.Errorf("%w: document exceeds %d bytes", ErrInvalidClient, maxDocumentBytes)
	}
	var doc document
	if err := json.Unmarshal(body, &doc); err != nil {
		return Metadata{}, fmt.Errorf("%w: malformed JSON", ErrInvalidClient)
	}
	metadata, err := validateDocument(rawURL, doc)
	if err != nil {
		return Metadata{}, err
	}
	if ttl := cacheTTL(resp.Header.Get("Cache-Control")); ttl > 0 {
		r.store(rawURL, metadata, ttl)
	}
	return metadata, nil
}

func validateDocument(rawURL string, doc document) (Metadata, error) {
	if doc.ClientID != rawURL {
		return Metadata{}, fmt.Errorf("%w: client_id does not match the document URL", ErrInvalidClient)
	}
	if strings.TrimSpace(doc.ClientName) == "" {
		return Metadata{}, fmt.Errorf("%w: client_name is required", ErrInvalidClient)
	}
	if len(doc.RedirectURIs) == 0 {
		return Metadata{}, fmt.Errorf("%w: redirect_uris is required", ErrInvalidClient)
	}
	for _, redirect := range doc.RedirectURIs {
		if err := ValidateRedirectURI(redirect); err != nil {
			return Metadata{}, fmt.Errorf("%w: %w", ErrInvalidClient, err)
		}
	}
	if !slices.Contains(doc.GrantTypes, "authorization_code") {
		return Metadata{}, fmt.Errorf("%w: authorization_code grant is required", ErrInvalidClient)
	}
	if !slices.Contains(doc.ResponseTypes, "code") {
		return Metadata{}, fmt.Errorf("%w: code response type is required", ErrInvalidClient)
	}
	if err := validateAuthMethods(doc); err != nil {
		return Metadata{}, err
	}
	return Metadata{
		ClientID:                 doc.ClientID,
		ClientName:               doc.ClientName,
		RedirectURIs:             append([]string(nil), doc.RedirectURIs...),
		GrantTypes:               append([]string(nil), doc.GrantTypes...),
		ResponseTypes:            append([]string(nil), doc.ResponseTypes...),
		TokenEndpointAuthMethods: append([]string(nil), doc.TokenEndpointAuthMethods...),
		TokenEndpointAuthMethod:  doc.TokenEndpointAuthMethod,
		Scope:                    doc.Scope,
	}, nil
}

func validateAuthMethods(doc document) error {
	for _, method := range doc.TokenEndpointAuthMethods {
		switch method {
		case "none":
		case "private_key_jwt":
			// We do not implement private_key_jwt; another method may still be usable.
		case "client_secret_post", "client_secret_basic", "client_secret_jwt":
			return fmt.Errorf("%w: shared-secret client authentication is not allowed", ErrInvalidClient)
		default:
			// Unknown methods are allowed only if none is also offered.
		}
	}
	if doc.TokenEndpointAuthMethod != "" {
		switch doc.TokenEndpointAuthMethod {
		case "none":
		case "private_key_jwt":
			return fmt.Errorf("%w: private_key_jwt is not supported", ErrInvalidClient)
		case "client_secret_post", "client_secret_basic", "client_secret_jwt":
			return fmt.Errorf("%w: shared-secret client authentication is not allowed", ErrInvalidClient)
		default:
			return fmt.Errorf("%w: unsupported token_endpoint_auth_method", ErrInvalidClient)
		}
	}
	if len(doc.TokenEndpointAuthMethods) > 0 && !slices.Contains(doc.TokenEndpointAuthMethods, "none") {
		return fmt.Errorf("%w: token_endpoint_auth_methods_supported must include none", ErrInvalidClient)
	}
	if doc.TokenEndpointAuthMethod != "" && len(doc.TokenEndpointAuthMethods) > 0 &&
		!slices.Contains(doc.TokenEndpointAuthMethods, doc.TokenEndpointAuthMethod) {
		return fmt.Errorf("%w: token_endpoint_auth_method is not in the supported list", ErrInvalidClient)
	}
	return nil
}

func validateClientIDURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("%w: client_id must be an absolute https URL", ErrInvalidClient)
	}
	if u.User != nil {
		return fmt.Errorf("%w: client_id must not contain userinfo", ErrInvalidClient)
	}
	if u.Fragment != "" {
		return fmt.Errorf("%w: client_id must not contain a fragment", ErrInvalidClient)
	}
	if u.Path == "" || u.Path == "/" {
		return fmt.Errorf("%w: client_id must contain a non-root path", ErrInvalidClient)
	}
	if hasDotSegment(u.Path) || hasDotSegment(u.EscapedPath()) {
		return fmt.Errorf("%w: client_id must not contain dot segments", ErrInvalidClient)
	}
	return nil
}

// ValidateRedirectURI checks that raw is an absolute http(s) redirect target
// without userinfo or a fragment. Plain http is allowed only on loopback.
func ValidateRedirectURI(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("redirect_uri must be an absolute URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("redirect_uri scheme must be http or https")
	}
	if u.User != nil || u.Fragment != "" {
		return errors.New("redirect_uri must not contain userinfo or a fragment")
	}
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return errors.New("http redirect_uri is allowed only on loopback")
	}
	return nil
}

func hasDotSegment(path string) bool {
	for segment := range strings.SplitSeq(path, "/") {
		if segment == "." || segment == ".." {
			return true
		}
	}
	return false
}

func jsonContentType(value string) bool {
	if value == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return false
	}
	return mediaType == "application/json" || strings.HasSuffix(mediaType, "+json")
}

func loopbackRedirectMatch(registered, requested string) bool {
	a, err := url.Parse(registered)
	if err != nil {
		return false
	}
	b, err := url.Parse(requested)
	if err != nil {
		return false
	}
	if !isLoopbackHost(a.Hostname()) || !isLoopbackHost(b.Hostname()) {
		return false
	}
	return a.Scheme == b.Scheme &&
		a.EscapedPath() == b.EscapedPath() &&
		a.RawQuery == b.RawQuery
}

func isLoopbackHost(host string) bool {
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

func (r *Resolver) lookup(rawURL string) (Metadata, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.cache[rawURL]
	if !ok || !r.now().Before(entry.expires) {
		if ok {
			delete(r.cache, rawURL)
		}
		return Metadata{}, false
	}
	return entry.metadata, true
}

func (r *Resolver) store(rawURL string, metadata Metadata, ttl time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cache[rawURL] = cacheEntry{metadata: metadata, expires: r.now().Add(ttl)}
}

func cacheTTL(header string) time.Duration {
	if header == "" {
		return defaultCacheTTL
	}
	lower := strings.ToLower(header)
	if strings.Contains(lower, "no-store") || strings.Contains(lower, "no-cache") {
		return 0
	}
	ttl := defaultCacheTTL
	for part := range strings.SplitSeq(header, ",") {
		part = strings.TrimSpace(part)
		if len(part) > len("max-age=") && strings.EqualFold(part[:len("max-age=")], "max-age=") {
			seconds, err := strconv.Atoi(part[len("max-age="):])
			if err == nil {
				if seconds <= 0 {
					return 0
				}
				ttl = time.Duration(seconds) * time.Second
			}
		}
	}
	if ttl < minCacheTTL {
		return minCacheTTL
	}
	if ttl > maxCacheTTL {
		return maxCacheTTL
	}
	return ttl
}

func secureClient(allowLoopback bool) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			var lastErr error
			for _, ip := range ips {
				if !allowLoopback && forbiddenIP(ip.IP) {
					lastErr = fmt.Errorf("refusing special-use address %s", ip.IP)
					continue
				}
				if allowLoopback && !ip.IP.IsLoopback() && forbiddenIP(ip.IP) {
					lastErr = fmt.Errorf("refusing special-use address %s", ip.IP)
					continue
				}
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			if lastErr == nil {
				lastErr = errors.New("no usable address")
			}
			return nil, lastErr
		},
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  5 * time.Second,
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 16 << 10,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("client metadata redirects are not allowed")
		},
	}
}

func forbiddenIP(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() ||
		!ip.IsGlobalUnicast()
}
