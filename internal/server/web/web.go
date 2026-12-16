// Package web serves the built SPA from the binary. The Vue build's index.html
// is the single entry point; every non-asset path falls back to it so the
// client router owns deep links.
package web

import (
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

//go:embed all:dist
var embedded embed.FS

// Meta is the per-instance head the SPA shell advertises to crawlers. The
// client still updates it on navigation; this is what a non-JS fetch sees.
type Meta struct {
	Title       string
	Description string
	Origin      string
	Path        string
	Locale      string
	NoIndex     bool
	// NotFound marks a deep link whose resource is unreadable. The SPA still
	// renders, but the response is 404 and must not be indexed.
	NotFound bool
	// Article marks a reading page so the head emits BlogPosting metadata.
	Article   bool
	CoverURL  string
	Published time.Time
	Modified  time.Time
	Author    string
}

// Server owns the static route tree: fingerprinted assets, public files, and
// the SPA fallback.
type Server struct {
	assets    http.FileSystem
	files     http.Handler
	immutable http.Handler
	index     []byte
	head      func(*http.Request) Meta
}

func New(head func(*http.Request) Meta) *Server {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err)
	}
	index, err := fs.ReadFile(embedded, "dist/index.html")
	if err != nil {
		panic(err)
	}
	assets := http.FS(sub)
	files := gzipFiles(assets)
	return &Server{
		assets:    assets,
		files:     files,
		immutable: cacheImmutable(files),
		index:     index,
		head:      head,
	}
}

func (s *Server) Register(mux *http.ServeMux) error {
	mux.Handle("/assets/", s.immutable)
	mux.HandleFunc("/", s.handle)
	return nil
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name != "" && name != "." {
		if file, err := s.assets.Open(name); err == nil {
			_ = file.Close()
			if strings.HasPrefix(name, "assets/") {
				s.immutable.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=3600")
			s.files.ServeHTTP(w, r)
			return
		}
	}

	// A missing file keeps its 404: answering index.html for /favicon.ico or a
	// stale asset hash would break caching and hide real deployment mistakes.
	if ext := path.Ext(name); ext != "" && ext != ".html" {
		http.NotFound(w, r)
		return
	}

	meta := Meta{}
	if s.head != nil {
		meta = s.head(r)
	}
	if meta.NotFound {
		w.WriteHeader(http.StatusNotFound)
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", mime.TypeByExtension(".html"))
	_, _ = w.Write(s.renderMeta(meta))
}

// gzipFiles serves the build's precompressed siblings when the client accepts
// gzip. vite-plugin-compression2 writes them next to every asset over its
// threshold, so negotiation costs one Open and no compression work.
func gzipFiles(assets http.FileSystem) http.Handler {
	files := http.FileServer(assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "." {
			name = ""
		}
		// A .gz sibling is an encoding of its asset, not an addressable file:
		// answering it raw would ship gzip bytes as application/gzip.
		if strings.HasSuffix(name, ".gz") {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		readable := r.Method == http.MethodGet || r.Method == http.MethodHead
		if name == "" {
			files.ServeHTTP(w, r)
			return
		}
		// The representation depends on Accept-Encoding whether or not gzip is
		// chosen, so shared caches must key on it in both cases.
		w.Header().Add("Vary", "Accept-Encoding")
		if !readable || !acceptsGzip(r.Header.Get("Accept-Encoding")) {
			files.ServeHTTP(w, r)
			return
		}
		file, err := assets.Open(name + ".gz")
		if err != nil {
			files.ServeHTTP(w, r)
			return
		}
		defer func() { _ = file.Close() }()
		stat, err := file.Stat()
		if err != nil || stat.IsDir() {
			files.ServeHTTP(w, r)
			return
		}
		// ServeContent types the response from the name it is given, so name the
		// original asset and set the header explicitly.
		if contentType := mime.TypeByExtension(path.Ext(name)); contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		w.Header().Set("Content-Encoding", "gzip")
		// Go skips Content-Length whenever a handler sets Content-Encoding
		// (net/http/fs.go), assuming the size it probed is the identity one.
		// Here it is the .gz size, so state it and avoid chunked framing.
		w.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))
		http.ServeContent(w, r, name, stat.ModTime(), file)
	})
}

// acceptsGzip reports whether an Accept-Encoding value permits gzip, honoring
// an explicit q=0 rejection. An explicit gzip entry wins over the * wildcard.
func acceptsGzip(header string) bool {
	star := false
	for entry := range strings.SplitSeq(header, ",") {
		coding, params, _ := strings.Cut(entry, ";")
		switch strings.ToLower(strings.TrimSpace(coding)) {
		case "gzip":
			q, present := quality(params)
			return !present || q > 0
		case "*":
			q, present := quality(params)
			star = !present || q > 0
		}
	}
	return star
}

// quality extracts the q parameter, reporting whether one was present.
func quality(params string) (float64, bool) {
	for param := range strings.SplitSeq(params, ";") {
		key, value, ok := strings.Cut(param, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "q") {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return 0, false
		}
		return q, true
	}
	return 1, false
}
