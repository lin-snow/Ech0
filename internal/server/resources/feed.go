package resources

import (
	"encoding/xml"
	"fmt"
	stdhtml "html"
	"net/http"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/internal/render"
	"github.com/lin-snow/ech0/internal/setting"
)

type atomFeed struct {
	XMLName  xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	Lang     string      `xml:"xml:lang,attr,omitempty"`
	Title    string      `xml:"title"`
	Subtitle string      `xml:"subtitle,omitempty"`
	ID       string      `xml:"id"`
	Updated  string      `xml:"updated"`
	Icon     string      `xml:"icon,omitempty"`
	Logo     string      `xml:"logo,omitempty"`
	Author   atomAuthor  `xml:"author"`
	Link     []atomLink  `xml:"link"`
	Entry    []atomEntry `xml:"entry"`
}

type atomAuthor struct {
	Name string `xml:"name"`
	URI  string `xml:"uri,omitempty"`
}

type atomLink struct {
	Rel    string `xml:"rel,attr,omitempty"`
	Type   string `xml:"type,attr,omitempty"`
	Href   string `xml:"href,attr"`
	Length int64  `xml:"length,attr,omitempty"`
}

type atomCategory struct {
	Term string `xml:"term,attr"`
}

type atomEntry struct {
	Title     string         `xml:"title"`
	ID        string         `xml:"id"`
	Published string         `xml:"published"`
	Updated   string         `xml:"updated"`
	Author    atomAuthor     `xml:"author"`
	Link      []atomLink     `xml:"link"`
	Category  []atomCategory `xml:"category"`
	Summary   string         `xml:"summary,omitempty"`
	Content   atomContent    `xml:"content"`
}

type atomContent struct {
	Type string `xml:"type,attr"`
	Body string `xml:",chardata"`
}

func (s *Server) feed(w http.ResponseWriter, r *http.Request) {
	if !s.initialized(r.Context()) {
		notReady(w)
		return
	}
	origin, ok := s.origin(w, r)
	if !ok {
		return
	}
	items, err := s.echoes.Feed(r.Context(), feedLimit)
	if err != nil {
		http.Error(w, "feed is unavailable", http.StatusInternalServerError)
		return
	}
	site := s.system()
	body, err := marshal(buildFeed(origin, site, items))
	if err != nil {
		http.Error(w, "feed is unavailable", http.StatusInternalServerError)
		return
	}
	serve(w, r, response{
		body:         body,
		contentType:  "application/atom+xml; charset=utf-8",
		cacheControl: "public, max-age=60, stale-while-revalidate=300",
		etag:         fingerprint(string(body)),
		lastModified: latestUpdate(items),
	})
}

func buildFeed(origin string, site setting.System, items []echo.FeedItem) atomFeed {
	updated := latestUpdate(items)
	if updated.IsZero() {
		updated = time.UnixMilli(0).UTC()
	}
	feed := atomFeed{
		Lang:     site.Locale,
		Title:    site.SiteTitle,
		Subtitle: oneLine(site.ServerName),
		ID:       origin + "/rss",
		Updated:  formatTime(updated),
		Icon:     origin + "/favicon.svg",
		Logo:     origin + "/favicon.svg",
		Author:   atomAuthor{Name: site.SiteTitle, URI: origin + "/"},
		Link: []atomLink{
			{Rel: "self", Type: "application/atom+xml", Href: origin + "/rss"},
			{Rel: "alternate", Type: "text/html", Href: origin + "/"},
		},
		Entry: make([]atomEntry, 0, len(items)),
	}
	for _, item := range items {
		echo := item.Echo
		link := origin + echoPath(echo)
		title := render.Clip(render.PlainText(echo.Content), 80)
		if echo.IsArticle() {
			title = echo.Title
		}
		if title == "" {
			title = site.SiteTitle + " · " + echo.CreatedAt.Format("2006-01-02")
		}
		published := echo.CreatedAt
		if echo.PublishedAt != nil {
			published = *echo.PublishedAt
		}
		summary := render.Excerpt(echo.Content, feedExcerptRunes)
		var content strings.Builder
		if echo.IsArticle() {
			content.WriteString(render.Markdown(echo.Content, origin))
		} else {
			content.WriteString(render.Literal(echo.Content))
		}
		for _, file := range item.Files {
			content.WriteString(render.AttachmentHTML(file, origin))
		}
		body := content.String()
		if len(body) > feedEntryMaxBytes {
			body = `<p>` + stdhtml.EscapeString(summary) + `</p><p><a href="` + stdhtml.EscapeString(link) + `">` + stdhtml.EscapeString(title) + `</a></p>`
		}
		entry := atomEntry{
			Title:     title,
			ID:        link,
			Published: formatTime(published),
			Updated:   formatTime(echo.UpdatedAt),
			Author:    atomAuthor{Name: item.Username},
			Link:      []atomLink{{Rel: "alternate", Type: "text/html", Href: link}},
			Summary:   summary,
			Content:   atomContent{Type: "html", Body: body},
		}
		for _, tag := range item.Tags {
			entry.Category = append(entry.Category, atomCategory{Term: tag.Name})
		}
		for _, file := range item.Files {
			entry.Link = append(entry.Link, atomLink{
				Rel:    "enclosure",
				Type:   file.MIMEType,
				Href:   render.FileLink(file, origin),
				Length: file.Size,
			})
		}
		feed.Entry = append(feed.Entry, entry)
	}
	return feed
}

// feedEntryMaxBytes caps one serialized entry so a large article cannot make
// the feed unbounded; the entry then falls back to its summary and link.
const (
	feedEntryMaxBytes = 256 << 10
	feedExcerptRunes  = 160
)

func echoPath(e entity.Echo) string {
	if e.IsArticle() {
		return "/articles/" + e.ID.Format()
	}
	return "/echo/" + e.ID.Format()
}

func latestUpdate(items []echo.FeedItem) time.Time {
	var latest time.Time
	for _, item := range items {
		if item.Echo.UpdatedAt.After(latest) {
			latest = item.Echo.UpdatedAt
		}
	}
	return latest
}

func oneLine(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339)
}

func notReady(w http.ResponseWriter) {
	http.Error(w, "not initialized", http.StatusNotFound)
}

func marshal(v any) ([]byte, error) {
	body, err := xml.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal xml: %w", err)
	}
	return append([]byte(xml.Header), body...), nil
}
