// Package server owns the process HTTP surface: the route trees, the shared
// middleware chain, and the listener lifecycle.
package server

import (
	"net/http"
	"net/netip"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/handler"
	"github.com/lin-snow/ech0/internal/middleware"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/server/api"
	authserver "github.com/lin-snow/ech0/internal/server/auth"
	"github.com/lin-snow/ech0/internal/server/web"
)

// Module is one route owner. Register may fail only for programming errors
// (bad patterns, unwired handlers); environment and network problems belong
// to Run, not to construction.
type Module interface {
	Register(mux *http.ServeMux) error
}

// RateLimitOptions carries the process-wide limiter and client-identity
// policy. A nil Limiter disables every rate-limit layer.
type RateLimitOptions struct {
	Limiter        ratelimit.Limiter
	TrustedProxies []netip.Prefix
	IPv6Prefix     int
	PreAuth        bool
}

// NewRouter builds the process handler: one mux per route tree, wrapped in the
// shared middleware chain.
func NewRouter(
	h *handler.APIHandler,
	mcpSvc Module,
	fileServer Module,
	authSvc *authserver.Server,
	captchaSvc Module,
	resolver *authn.Resolver,
	origin string,
	rate RateLimitOptions,
) (http.Handler, error) {
	mux := http.NewServeMux()

	modules := []Module{api.New(h)}
	if authSvc != nil {
		modules = append(modules, authSvc)
	}
	// The challenge surface is public by design: it is mounted outside /api/ so
	// the gateway tree and the SPA fallback stay untouched.
	if captchaSvc != nil {
		modules = append(modules, captchaSvc)
	}
	modules = append(modules, fileServer, mcpSvc, web.New())
	for _, m := range modules {
		if err := m.Register(mux); err != nil {
			return nil, err
		}
	}

	mux.HandleFunc("/healthz", healthHandler)

	// Exact matches for the bare API prefixes: without them the mux would
	// redirect to /api/ or hand the request to the SPA fallback.
	mux.HandleFunc("/files", routeNotFound)

	// Request-id is outermost so every later layer — access log, panic log —
	// can attribute the line; access-log wraps recover so a recovered panic
	// is logged with the status it produced.
	chain := []middleware.Middleware{
		middleware.RequestID,
		clientip.NewResolver(rate.TrustedProxies, rate.IPv6Prefix).Middleware,
		middleware.AccessLog,
		middleware.Recover,
		middleware.OriginCheck(origin),
	}
	if rate.PreAuth && rate.Limiter != nil {
		chain = append(chain, middleware.PreAuth(rate.Limiter, rate.IPv6Prefix))
	}
	chain = append(chain, middleware.Authenticate(resolver))
	if rate.Limiter != nil {
		chain = append(chain, middleware.RateLimit(rate.Limiter, rate.IPv6Prefix))
	}
	return middleware.Chain(mux, chain...), nil
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}

func routeNotFound(w http.ResponseWriter, r *http.Request) {
	apierror.Write(w, r, apierror.RouteNotFound())
}
