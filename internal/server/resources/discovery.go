package resources

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/lin-snow/ech0/internal/setting"
)

func (s *Server) robots(w http.ResponseWriter, r *http.Request) {
	origin, ok := s.origin(w, r)
	if !ok {
		return
	}
	body := robotsTxt(origin, s.initialized(r.Context()))
	serve(w, r, response{
		body:         []byte(body),
		contentType:  "text/plain; charset=utf-8",
		cacheControl: "public, max-age=60",
		etag:         fingerprint(body),
	})
}

func robotsTxt(origin string, ready bool) string {
	if !ready {
		return "User-agent: *\nDisallow: /\n"
	}
	paths := []string{
		"/api/", "/panel", "/auth", "/setup", "/device", "/oauth/", "/zen",
		"/files/uploads", "/files/storages", "/storages",
	}
	var body strings.Builder
	body.WriteString("User-agent: *\n")
	for _, path := range paths {
		body.WriteString("Disallow: ")
		body.WriteString(path)
		body.WriteByte('\n')
	}
	body.WriteString("\nSitemap: ")
	body.WriteString(origin)
	body.WriteString("/sitemap.xml\n")
	return body.String()
}

func (s *Server) llms(w http.ResponseWriter, r *http.Request) {
	if !s.initialized(r.Context()) {
		notReady(w)
		return
	}
	origin, ok := s.origin(w, r)
	if !ok {
		return
	}
	site := s.system()
	body := buildLLMsTxt(origin, site)
	serve(w, r, response{
		body:         []byte(body),
		contentType:  "text/plain; charset=utf-8",
		cacheControl: "public, max-age=300",
		etag:         fingerprint(body),
	})
}

func buildLLMsTxt(origin string, site setting.System) string {
	description := oneLine(site.ServerName)
	if description == "" {
		description = site.SiteTitle
	}
	var body strings.Builder
	body.WriteString("# " + site.SiteTitle + "\n\n")
	body.WriteString("> " + description + "\n\n")
	body.WriteString("Public notes published from " + origin + ".\n\n")
	body.WriteString("## Content\n\n")
	body.WriteString("- [Home](" + origin + "/): public timeline\n")
	body.WriteString("- [About](" + origin + "/about)\n")
	if strings.TrimSpace(site.PrivacyPolicy) != "" {
		body.WriteString("- [Privacy](" + origin + "/privacy)\n")
	}
	body.WriteString("- [RSS](" + origin + "/rss): Atom feed of public echoes\n")
	body.WriteString("- [Sitemap](" + origin + "/sitemap.xml): canonical public URLs\n")
	body.WriteString("\n## Developer and agent resources\n\n")
	body.WriteString("- [Public settings](" + origin + "/api/v1/settings:public): instance metadata; no secrets\n")
	body.WriteString("- [Connect profile](" + origin + "/api/v1/connect/profile): instance identity for peer discovery\n")
	body.WriteString("- [AI catalog](" + origin + "/.well-known/ard.json): Agent Resource Discovery catalog\n")
	body.WriteString("- [MCP server card](" + origin + "/mcp/server-card): how to connect an MCP client\n")
	body.WriteString("- [MCP endpoint](" + origin + "/mcp): Streamable HTTP over POST; authorization required\n")
	return body.String()
}

func (s *Server) agentCatalog(w http.ResponseWriter, r *http.Request) {
	if !s.initialized(r.Context()) {
		notReady(w)
		return
	}
	origin, ok := s.origin(w, r)
	if !ok {
		return
	}
	site := s.system()
	doc := buildAgentCatalog(origin, site.SiteTitle)
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		http.Error(w, "agent catalog is unavailable", http.StatusInternalServerError)
		return
	}
	body = append(body, '\n')
	serve(w, r, response{
		body:         body,
		contentType:  "application/ai-catalog+json",
		cacheControl: "public, max-age=300",
		etag:         fingerprint(string(body)),
	})
}

type agentCatalog struct {
	Context     string          `json:"@context,omitempty"`
	SpecVersion string          `json:"specVersion"`
	Host        agentHost       `json:"host"`
	Entries     []agentResource `json:"entries"`
}

type agentHost struct {
	DisplayName      string `json:"displayName"`
	DocumentationURL string `json:"documentationUrl,omitempty"`
	LogoURL          string `json:"logoUrl,omitempty"`
}

type agentResource struct {
	Identifier            string   `json:"identifier"`
	DisplayName           string   `json:"displayName"`
	Type                  string   `json:"type"`
	URL                   string   `json:"url"`
	RepresentativeQueries []string `json:"representativeQueries,omitempty"`
}

func buildAgentCatalog(origin, title string) agentCatalog {
	return agentCatalog{
		Context:     "https://agenticresourcediscovery.org/context/v1",
		SpecVersion: "0.9",
		Host: agentHost{
			DisplayName:      title,
			DocumentationURL: origin + "/llms.txt",
			LogoURL:          origin + "/favicon.svg",
		},
		Entries: []agentResource{{
			Identifier:  "urn:air:" + agentPublisher(origin) + ":ech0:mcp",
			DisplayName: title + " MCP",
			Type:        "application/mcp-server-card+json",
			URL:         origin + "/mcp/server-card",
			RepresentativeQueries: []string{
				"Read the latest public posts",
				"Publish a note to this Ech0 instance",
				"Search public echoes",
			},
		}},
	}
}

// agentPublisher returns the FQDN segment of an ARD urn:air identifier. Ports
// and IPv6 literals cannot appear there; local development falls back to a
// stable, valid label.
func agentPublisher(origin string) string {
	parsed, err := url.Parse(origin)
	if err != nil {
		return "localhost"
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host == "" || strings.Contains(host, ":") {
		return "localhost"
	}
	return host
}
