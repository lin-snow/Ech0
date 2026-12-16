package resources

import (
	"encoding/xml"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/internal/setting"
)

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type sitemapIndex struct {
	XMLName  xml.Name       `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 sitemapindex"`
	Sitemaps []sitemapEntry `xml:"sitemap"`
}

type sitemapEntry struct {
	Loc string `xml:"loc"`
}

func (s *Server) sitemap(w http.ResponseWriter, r *http.Request) {
	if !s.initialized(r.Context()) {
		notReady(w)
		return
	}
	origin, ok := s.origin(w, r)
	if !ok {
		return
	}
	site := s.system()
	count, _, err := s.echoes.PublicStats(r.Context())
	if err != nil {
		http.Error(w, "sitemap is unavailable", http.StatusInternalServerError)
		return
	}
	if count+staticURLCount(site) > sitemapMaxURLs {
		pages := (count + sitemapShardURLs - 1) / sitemapShardURLs
		index := sitemapIndex{Sitemaps: make([]sitemapEntry, 0, pages)}
		for page := 1; page <= pages; page++ {
			index.Sitemaps = append(index.Sitemaps, sitemapEntry{
				Loc: origin + "/sitemaps/" + strconv.Itoa(page) + ".xml",
			})
		}
		s.writeSitemap(w, r, index)
		return
	}
	entries, err := s.echoes.PublicEchoRefs(r.Context(), count, 0)
	if err != nil {
		http.Error(w, "sitemap is unavailable", http.StatusInternalServerError)
		return
	}
	s.writeSitemap(w, r, buildURLSet(origin, site, entries, true))
}

func (s *Server) sitemapShard(w http.ResponseWriter, r *http.Request) {
	if !s.initialized(r.Context()) {
		notReady(w)
		return
	}
	name := r.PathValue("page")
	number := strings.TrimSuffix(name, ".xml")
	if number == name || strings.HasPrefix(number, "-") {
		http.NotFound(w, r)
		return
	}
	page, err := strconv.Atoi(number)
	if err != nil || page < 1 {
		http.NotFound(w, r)
		return
	}
	origin, ok := s.origin(w, r)
	if !ok {
		return
	}
	site := s.system()
	count, _, err := s.echoes.PublicStats(r.Context())
	if err != nil {
		http.Error(w, "sitemap is unavailable", http.StatusInternalServerError)
		return
	}
	offset := (page - 1) * sitemapShardURLs
	if count+staticURLCount(site) <= sitemapMaxURLs || offset >= count {
		http.NotFound(w, r)
		return
	}
	entries, err := s.echoes.PublicEchoRefs(r.Context(), sitemapShardURLs, offset)
	if err != nil {
		http.Error(w, "sitemap is unavailable", http.StatusInternalServerError)
		return
	}
	s.writeSitemap(w, r, buildURLSet(origin, site, entries, page == 1))
}

func (s *Server) writeSitemap(w http.ResponseWriter, r *http.Request, doc any) {
	body, err := marshal(doc)
	if err != nil {
		http.Error(w, "sitemap is unavailable", http.StatusInternalServerError)
		return
	}
	serve(w, r, response{
		body:         body,
		contentType:  "application/xml; charset=utf-8",
		cacheControl: "public, max-age=60, stale-while-revalidate=300",
		etag:         fingerprint(string(body)),
	})
}

func buildURLSet(origin string, site setting.System, entries []echo.PublicEchoRef, static bool) sitemapURLSet {
	set := sitemapURLSet{URLs: make([]sitemapURL, 0, len(entries)+staticURLCount(site))}
	if static {
		// The static pages have no per-page modification timestamp; omitting
		// lastmod is better than advertising a timeline-wide one.
		set.URLs = append(set.URLs, sitemapURL{Loc: origin + "/"})
		set.URLs = append(set.URLs, sitemapURL{Loc: origin + "/articles"})
		set.URLs = append(set.URLs, sitemapURL{Loc: origin + "/about"})
		if strings.TrimSpace(site.PrivacyPolicy) != "" {
			set.URLs = append(set.URLs, sitemapURL{Loc: origin + "/privacy"})
		}
	}
	for _, entry := range entries {
		path := "/echo/"
		if entry.Kind == entity.EchoKindArticle {
			path = "/articles/"
		}
		set.URLs = append(set.URLs, sitemapURL{
			Loc:     origin + path + entry.ID.Format(),
			LastMod: sitemapTime(entry.UpdatedAt),
		})
	}
	return set
}

func staticURLCount(site setting.System) int {
	count := 3
	if strings.TrimSpace(site.PrivacyPolicy) != "" {
		count++
	}
	return count
}

func sitemapTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
