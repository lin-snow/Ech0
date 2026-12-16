// Package resources serves the instance's machine-readable surface: the Atom
// feed, sitemap, robots policy, llms.txt, and agent-resource catalog. It is a
// public read layer; authorization stays in the services it calls.
package resources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/features/auth"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/internal/features/settings"
	"github.com/lin-snow/ech0/internal/setting"
)

const (
	feedLimit = 20
	// sitemaps.org allows 50,000 URLs per file. Reserve room for the static
	// pages that ride in the first shard.
	sitemapMaxURLs   = 50_000
	sitemapShardURLs = sitemapMaxURLs - 3
)

// Setup reports whether an admin has completed first-run setup. Until then
// every discovery resource answers 404 and robots.txt closes the site.
type Setup interface {
	SetupStatus(context.Context) (bool, error)
}

type Server struct {
	echoes   *echo.EchoService
	settings *settings.SettingService
	setup    Setup
}

func New(echoes *echo.EchoService, settings *settings.SettingService, setup Setup) *Server {
	return &Server{echoes: echoes, settings: settings, setup: setup}
}

func (s *Server) Register(mux *http.ServeMux) error {
	mux.HandleFunc("GET /rss", s.feed)
	mux.HandleFunc("GET /sitemap.xml", s.sitemap)
	mux.HandleFunc("GET /sitemaps/{page}", s.sitemapShard)
	mux.HandleFunc("GET /robots.txt", s.robots)
	mux.HandleFunc("GET /llms.txt", s.llms)
	mux.HandleFunc("GET /.well-known/ard.json", s.agentCatalog)
	mux.HandleFunc("GET /.well-known/ai-catalog.json", s.agentCatalog)
	return nil
}

func (s *Server) system() setting.System {
	if s.settings == nil {
		return setting.System{SiteTitle: "Ech0", ServerName: "Ech0"}
	}
	value, ok := setting.Value[setting.System](s.settings.Snapshot(), setting.KeySystem)
	if !ok {
		return setting.System{SiteTitle: "Ech0", ServerName: "Ech0"}
	}
	return value
}

func (s *Server) initialized(ctx context.Context) bool {
	if s.setup == nil {
		return true
	}
	ready, err := s.setup.SetupStatus(ctx)
	return err == nil && ready
}

// origin resolves the one public base URL, matching OAuth's issuer rules. A
// TLS-terminating proxy must set server_url; forwarded headers are not
// trusted endpoint-by-endpoint.
func (s *Server) origin(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.settings == nil {
		http.Error(w, "discovery is unavailable", http.StatusServiceUnavailable)
		return "", false
	}
	origin, err := auth.Issuer(s.settings, r)
	if err != nil {
		status := http.StatusServiceUnavailable
		if !errors.Is(err, auth.ErrServerURL) {
			status = http.StatusInternalServerError
		}
		http.Error(w, "public server URL is not configured", status)
		return "", false
	}
	return origin, true
}

type response struct {
	body         []byte
	contentType  string
	cacheControl string
	etag         string
	lastModified time.Time
}

func serve(w http.ResponseWriter, r *http.Request, res response) {
	header := w.Header()
	header.Set("Content-Type", res.contentType)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", res.cacheControl)
	if res.etag != "" {
		header.Set("Etag", res.etag)
	}
	if !res.lastModified.IsZero() {
		header.Set("Last-Modified", res.lastModified.UTC().Format(http.TimeFormat))
	}
	if notModified(r, res.etag, res.lastModified) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	header.Set("Content-Length", strconv.Itoa(len(res.body)))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.body)
}

func notModified(r *http.Request, etag string, lastModified time.Time) bool {
	if inm := r.Header.Get("If-None-Match"); inm != "" {
		return etag != "" && etagMatches(inm, etag)
	}
	ims := r.Header.Get("If-Modified-Since")
	if ims == "" || lastModified.IsZero() {
		return false
	}
	since, err := http.ParseTime(ims)
	if err != nil {
		return false
	}
	return !lastModified.Truncate(time.Second).After(since)
}

func etagMatches(header, etag string) bool {
	for candidate := range strings.SplitSeq(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" {
			return true
		}
		if strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}

// fingerprint makes a strong ETag from everything that shapes a body: origin,
// settings, and the public timeline's size and newest timestamp.
func fingerprint(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}
