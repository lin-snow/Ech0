package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"net/http"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/auth"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/internal/features/settings"
	"github.com/lin-snow/ech0/internal/render"
	"github.com/lin-snow/ech0/internal/setting"
)

// Setup reports whether first-run setup has completed.
type Setup interface {
	SetupStatus(context.Context) (bool, error)
}

// Head derives the SPA shell's public metadata from instance settings.
type Head struct {
	settings *settings.SettingService
	setup    Setup
	articles ArticleReader
}

// ArticleReader is the read edge the shell uses to describe a reading page.
type ArticleReader interface {
	Get(context.Context, authz.Actor, string) (echo.EchoView, error)
}

func NewHead(settings *settings.SettingService, setup Setup, articles ArticleReader) *Head {
	return &Head{settings: settings, setup: setup, articles: articles}
}

func (h *Head) Meta(r *http.Request) Meta {
	site, _ := setting.Value[setting.System](h.settings.Snapshot(), setting.KeySystem)
	title := site.SiteTitle
	if title == "" {
		title = "Ech0"
	}
	origin, _ := auth.Issuer(h.settings, r)
	ready := true
	if h.setup != nil {
		if initialized, err := h.setup.SetupStatus(r.Context()); err == nil {
			ready = initialized
		}
	}
	meta := Meta{
		Title:       title,
		Description: strings.Join(strings.Fields(site.ServerName), " "),
		Origin:      origin,
		Path:        canonicalPath(r.URL.EscapedPath()),
		Locale:      site.Locale,
		NoIndex:     noIndex(r.URL.Path, ready),
	}
	if id, ok := articleID(r.URL.Path); ok && h.articles != nil {
		view, err := h.articles.Get(r.Context(), authz.ActorFrom(r.Context()), id)
		if err != nil {
			return Meta{
				Title:       "Not found",
				Description: meta.Description,
				Origin:      origin,
				Path:        meta.Path,
				Locale:      site.Locale,
				NoIndex:     true,
				NotFound:    true,
			}
		}
		e := view.Echo
		meta.Article = true
		meta.Title = e.Title
		if meta.Title != "" {
			meta.Title += " · " + title
		}
		if excerpt := render.Excerpt(e.Content, 200); excerpt != "" {
			meta.Description = excerpt
		}
		meta.NoIndex = e.Status == entity.EchoStatusDraft
		meta.Published = e.CreatedAt
		if e.PublishedAt != nil {
			meta.Published = *e.PublishedAt
		}
		meta.Modified = e.UpdatedAt
		meta.Author = view.Nickname
		if meta.Author == "" {
			meta.Author = view.Username
		}
		for _, attachment := range view.Attachments {
			if attachment.IsCover {
				meta.CoverURL = render.FileLink(attachment.File, origin)
				break
			}
		}
	}
	return meta
}

// articleID reports whether path is one article reading page and returns its
// Echo id.
func articleID(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, "/articles/")
	if !ok || rest == "" || strings.Contains(rest, "/") {
		return "", false
	}
	if _, ok := entity.ParseEchoID(rest); !ok {
		return "", false
	}
	return rest, true
}

func noIndex(path string, ready bool) bool {
	return !ready ||
		strings.HasPrefix(path, "/panel") ||
		path == "/zen" ||
		path == "/auth" ||
		path == "/setup" ||
		path == "/device"
}

func (s *Server) render(r *http.Request) []byte {
	if s.head == nil {
		return s.index
	}
	return s.renderMeta(s.head(r))
}

func (s *Server) renderMeta(meta Meta) []byte {
	start := bytes.Index(s.index, []byte("<!--ECH0_SEO_START-->"))
	end := bytes.Index(s.index, []byte("<!--ECH0_SEO_END-->"))
	if start < 0 || end < start {
		return s.index
	}
	end += len("<!--ECH0_SEO_END-->")
	return bytes.Join([][]byte{
		s.index[:start],
		[]byte(seoBlock(meta)),
		s.index[end:],
	}, nil)
}

func seoBlock(meta Meta) string {
	title := meta.Title
	if title == "" {
		title = "Ech0"
	}
	description := meta.Description
	if description == "" {
		description = "Ech0 is a self-hosted publishing space for notes, writing, and links."
	}
	origin := strings.TrimRight(meta.Origin, "/")
	path := canonicalPath(meta.Path)
	url := origin + path
	image := meta.CoverURL
	if image == "" {
		image = origin + "/og-cover.jpg"
	}
	locale := strings.ReplaceAll(meta.Locale, "-", "_")
	if locale == "" {
		locale = "zh_CN"
	}
	robots := "index,follow,max-image-preview:large"
	if meta.NoIndex {
		robots = "noindex,nofollow"
	}
	escapedTitle := stdhtml.EscapeString(title)
	escapedDescription := stdhtml.EscapeString(description)
	escapedURL := stdhtml.EscapeString(url)
	escapedImage := stdhtml.EscapeString(image)
	escapedOrigin := stdhtml.EscapeString(origin)

	doc := map[string]any{
		"@context":    "https://schema.org",
		"@type":       "WebSite",
		"name":        title,
		"description": description,
		"url":         url,
		"publisher": map[string]any{
			"@type": "Organization",
			"name":  title,
			"logo":  origin + "/Ech0.png",
		},
	}
	ogType := "website"
	if meta.Article {
		ogType = "article"
		doc = map[string]any{
			"@context":         "https://schema.org",
			"@type":            "BlogPosting",
			"headline":         title,
			"description":      description,
			"url":              url,
			"mainEntityOfPage": url,
			"image":            image,
			"publisher": map[string]any{
				"@type": "Organization",
				"name":  title,
				"logo":  origin + "/Ech0.png",
			},
		}
		if meta.Author != "" {
			doc["author"] = map[string]any{"@type": "Person", "name": meta.Author}
		}
		if !meta.Published.IsZero() {
			doc["datePublished"] = meta.Published.UTC().Format(time.RFC3339)
		}
		if !meta.Modified.IsZero() {
			doc["dateModified"] = meta.Modified.UTC().Format(time.RFC3339)
		}
	}
	ld, _ := json.Marshal(doc)

	var block strings.Builder
	block.WriteString("<!--ECH0_SEO_START-->\n")
	fmt.Fprintf(&block, "    <meta name=\"description\" content=\"%s\" />\n", escapedDescription)
	fmt.Fprintf(&block, "    <meta name=\"robots\" content=\"%s\" />\n", robots)
	fmt.Fprintf(&block, "    <link rel=\"canonical\" href=\"%s\" />\n", escapedURL)
	fmt.Fprintf(&block, "    <link rel=\"alternate\" type=\"application/atom+xml\" title=\"%s Atom Feed\" href=\"%s/rss\" />\n", escapedTitle, escapedOrigin)
	fmt.Fprintf(&block, "    <link rel=\"ard\" href=\"%s/.well-known/ard.json\" />\n", escapedOrigin)
	fmt.Fprintf(&block, "    <link rel=\"describedby\" type=\"text/plain\" href=\"%s/llms.txt\" />\n", escapedOrigin)
	fmt.Fprintf(&block, "    <meta property=\"og:type\" content=\"%s\" />\n", ogType)
	fmt.Fprintf(&block, "    <meta property=\"og:site_name\" content=\"%s\" />\n", escapedTitle)
	fmt.Fprintf(&block, "    <meta property=\"og:title\" content=\"%s\" />\n", escapedTitle)
	fmt.Fprintf(&block, "    <meta property=\"og:description\" content=\"%s\" />\n", escapedDescription)
	fmt.Fprintf(&block, "    <meta property=\"og:url\" content=\"%s\" />\n", escapedURL)
	fmt.Fprintf(&block, "    <meta property=\"og:image\" content=\"%s\" />\n", escapedImage)
	fmt.Fprintf(&block, "    <meta property=\"og:image:alt\" content=\"%s\" />\n", escapedTitle)
	fmt.Fprintf(&block, "    <meta property=\"og:locale\" content=\"%s\" />\n", locale)
	if meta.Article {
		if !meta.Published.IsZero() {
			fmt.Fprintf(&block, "    <meta property=\"article:published_time\" content=\"%s\" />\n", meta.Published.UTC().Format(time.RFC3339))
		}
		if !meta.Modified.IsZero() {
			fmt.Fprintf(&block, "    <meta property=\"article:modified_time\" content=\"%s\" />\n", meta.Modified.UTC().Format(time.RFC3339))
		}
	}
	block.WriteString("    <meta name=\"twitter:card\" content=\"summary_large_image\" />\n")
	fmt.Fprintf(&block, "    <meta name=\"twitter:title\" content=\"%s\" />\n", escapedTitle)
	fmt.Fprintf(&block, "    <meta name=\"twitter:description\" content=\"%s\" />\n", escapedDescription)
	fmt.Fprintf(&block, "    <meta name=\"twitter:image\" content=\"%s\" />\n", escapedImage)
	fmt.Fprintf(&block, "    <title>%s</title>\n", escapedTitle)
	fmt.Fprintf(&block, "    <script id=\"website-jsonld\" type=\"application/ld+json\">%s</script>\n", string(ld))
	block.WriteString("<!--ECH0_SEO_END-->")
	return block.String()
}

func cacheImmutable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		next.ServeHTTP(w, r)
	})
}

func canonicalPath(value string) string {
	if value == "" || value == "/" {
		return "/"
	}
	return strings.TrimSuffix(value, "/")
}
