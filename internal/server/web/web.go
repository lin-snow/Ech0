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
	"strings"
)

//go:embed all:dist
var embedded embed.FS

// Server owns the static route tree: fingerprinted assets, public files, and
// the SPA fallback.
type Server struct {
	assets http.FileSystem
}

func New() *Server {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err)
	}
	return &Server{assets: http.FS(sub)}
}

func (s *Server) Register(mux *http.ServeMux) error {
	fileServer := http.FileServer(s.assets)
	mux.Handle("/assets/", cacheImmutable(fileServer))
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
				cacheImmutable(http.FileServer(s.assets)).ServeHTTP(w, r)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.FileServer(s.assets).ServeHTTP(w, r)
			return
		}
	}

	// A missing file keeps its 404: answering index.html for /favicon.ico or a
	// stale asset hash would break caching and hide real deployment mistakes.
	if ext := path.Ext(name); ext != "" && ext != ".html" {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", mime.TypeByExtension(".html"))
	index, err := fs.ReadFile(embedded, "dist/index.html")
	if err != nil {
		http.Error(w, "web assets unavailable", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(index)
}

func cacheImmutable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		next.ServeHTTP(w, r)
	})
}
