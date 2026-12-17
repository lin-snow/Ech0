package file

import "net/http"

// Server owns the file route tree (/files, /storages). The policy behind it is
// the Service ports; this package owns only the HTTP shape.
type Server struct {
	handler *FileRoutes
}

func (s *Server) Register(mux *http.ServeMux) error {
	s.handler.Register(mux)
	return nil
}
