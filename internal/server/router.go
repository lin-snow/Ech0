// Package server owns the process HTTP surface: the route trees, the shared
// middleware chain, and the listener lifecycle.
package server

import (
	"net/http"
	"net/netip"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/audit"
	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/server/api"
	"github.com/lin-snow/ech0/internal/server/middleware"
	"github.com/lin-snow/ech0/internal/visitor"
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
	handlers api.Handlers,
	mcpSvc Module,
	fileServer Module,
	authSvc Module,
	captchaSvc Module,
	resourcesSvc Module,
	webSvc Module,
	resolver *authn.Resolver,
	visitorSigner *visitor.Signer,
	origin string,
	rate RateLimitOptions,
) (http.Handler, error) {
	mux := http.NewServeMux()

	modules := []Module{api.New(handlers)}
	if authSvc != nil {
		modules = append(modules, authSvc)
	}
	// The challenge surface is public by design: it is mounted outside /api/ so
	// the gateway tree and the SPA fallback stay untouched.
	if captchaSvc != nil {
		modules = append(modules, captchaSvc)
	}
	if resourcesSvc != nil {
		modules = append(modules, resourcesSvc)
	}
	modules = append(modules, fileServer, mcpSvc, webSvc)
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
		middleware.Observe(audit.LogSink{}),
		middleware.ClientIP(clientip.NewResolver(rate.TrustedProxies, rate.IPv6Prefix)),
		middleware.AccessLog,
		middleware.Recover,
		middleware.NoStore("/api/v1/setup"),
		middleware.CORS(origin),
	}
	if rate.PreAuth && rate.Limiter != nil {
		chain = append(chain, middleware.PreAuth(rate.Limiter, rate.IPv6Prefix))
	}
	chain = append(chain, middleware.Authenticate(resolver))
	// The Visitor identity is anonymous-only and must see the authentication
	// result, so it sits after Authenticate and before the rate limiter.
	chain = append(chain, middleware.Visitor(visitorSigner))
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
