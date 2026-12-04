package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const (
	// readHeaderTimeout bounds how long a client may take to send request
	// headers, so idle or slow connections cannot pin a worker forever. Bodies
	// and responses are not bounded here: uploads and SSE streams are
	// legitimately long, and the request context still ends on disconnect.
	readHeaderTimeout = 15 * time.Second
	// idleTimeout closes keep-alive connections that send nothing.
	idleTimeout = 2 * time.Minute
)

type Config struct {
	Addr string
}

// Server owns the HTTP listener. Run serves; Stop drains. The shutdown budget
// belongs to the process, so it is not configured here.
type Server struct {
	httpServer *http.Server
	listener   net.Listener
}

func New(cfg Config, handler http.Handler) *Server {
	return &Server{httpServer: &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}}
}

// Run serves until ctx is done or Serve fails. It does not drain: Stop owns
// shutdown, so in-flight requests survive until the process stops them.
func (s *Server) Run(ctx context.Context) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", s.httpServer.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.httpServer.Addr, err)
	}
	s.listener = ln

	serveErr := make(chan error, 1)
	go func() { serveErr <- s.httpServer.Serve(ln) }()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		return nil
	}
}

// Stop drains in-flight requests within ctx and aborts what is left. It is safe
// on a server that never started.
func (s *Server) Stop(ctx context.Context) error {
	if s.listener == nil {
		return nil
	}
	slog.Info("http server draining")
	if err := s.httpServer.Shutdown(ctx); err != nil {
		_ = s.httpServer.Close()
		return fmt.Errorf("shutdown: %w", err)
	}
	s.listener = nil
	return nil
}
