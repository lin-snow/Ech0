package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lin-snow/ech0/internal/features/auth"
	"github.com/lin-snow/ech0/internal/setting"
)

const (
	cardPath      = "/mcp/server-card"
	cardMediaType = "application/mcp-server-card+json"
	cardSchema    = "https://static.modelcontextprotocol.io/schemas/v1/server-card.schema.json"
)

type serverCard struct {
	Schema      string          `json:"$schema"`
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Version     string          `json:"version"`
	Description string          `json:"description"`
	WebsiteURL  string          `json:"websiteUrl"`
	Repository  *cardRepository `json:"repository,omitempty"`
	Icons       []cardIcon      `json:"icons,omitempty"`
	Remotes     []cardRemote    `json:"remotes"`
}

type cardRepository struct {
	URL    string `json:"url"`
	Source string `json:"source"`
}

type cardIcon struct {
	Src      string   `json:"src"`
	MIMEType string   `json:"mimeType,omitempty"`
	Sizes    []string `json:"sizes,omitempty"`
}

type cardRemote struct {
	Type                      string       `json:"type"`
	URL                       string       `json:"url"`
	SupportedProtocolVersions []string     `json:"supportedProtocolVersions,omitempty"`
	Headers                   []cardHeader `json:"headers,omitempty"`
}

type cardHeader struct {
	Name        string                  `json:"name"`
	Description string                  `json:"description,omitempty"`
	IsRequired  bool                    `json:"isRequired,omitempty"`
	IsSecret    bool                    `json:"isSecret,omitempty"`
	Value       string                  `json:"value,omitempty"`
	Variables   map[string]cardVariable `json:"variables,omitempty"`
}

type cardVariable struct {
	Description string `json:"description,omitempty"`
	IsRequired  bool   `json:"isRequired,omitempty"`
	IsSecret    bool   `json:"isSecret,omitempty"`
}

// card is public, pre-connection metadata: it says how to reach this
// instance's MCP endpoint, never which tools a token can call.
func (s *Server) card(w http.ResponseWriter, r *http.Request) {
	if s.setup != nil {
		ready, err := s.setup.SetupStatus(r.Context())
		if err != nil || !ready {
			http.NotFound(w, r)
			return
		}
	}
	if s.settings == nil {
		http.Error(w, "server card is unavailable", http.StatusServiceUnavailable)
		return
	}
	origin, err := auth.Issuer(s.settings, r)
	if err != nil {
		http.Error(w, "public server URL is not configured", http.StatusServiceUnavailable)
		return
	}
	site, _ := setting.Value[setting.System](s.settings.Snapshot(), setting.KeySystem)
	body, err := json.MarshalIndent(buildCard(origin, site, s.version), "", "  ")
	if err != nil {
		http.Error(w, "server card is unavailable", http.StatusInternalServerError)
		return
	}
	body = append(body, '\n')
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("Content-Type", cardMediaType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Etag", etag)
	if inm := r.Header.Get("If-None-Match"); inm != "" && etagMatches(inm, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func clipRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func buildCard(origin string, site setting.System, version string) serverCard {
	if version == "" {
		version = "dev"
	}
	title := site.SiteTitle
	if title == "" {
		title = "Ech0"
	}
	description := clipRunes(strings.Join(strings.Fields(site.ServerName), " "), 100)
	if description == "" {
		description = "Ech0"
	}
	return serverCard{
		Schema:      cardSchema,
		Name:        "io.github.lin-snow/ech0",
		Title:       clipRunes(title, 100),
		Version:     clipRunes(version, 255),
		Description: description,
		WebsiteURL:  origin,
		Repository: &cardRepository{
			URL:    "https://github.com/lin-snow/ech0",
			Source: "github",
		},
		Icons: []cardIcon{{
			Src:      origin + "/favicon.svg",
			MIMEType: "image/svg+xml",
			Sizes:    []string{"any"},
		}},
		Remotes: []cardRemote{{
			Type:                      "streamable-http",
			URL:                       origin + "/mcp",
			SupportedProtocolVersions: sdkmcp.SupportedProtocolVersions(),
			Headers: []cardHeader{{
				Name:        "Authorization",
				Description: "Bearer token issued by this Ech0 instance",
				IsRequired:  true,
				IsSecret:    true,
				Value:       "Bearer {token}",
				Variables: map[string]cardVariable{
					"token": {Description: "OAuth access token", IsRequired: true, IsSecret: true},
				},
			}},
		}},
	}
}

func etagMatches(header, etag string) bool {
	for candidate := range strings.SplitSeq(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}
