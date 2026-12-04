// Package api mounts the gRPC gateway under /api/ and owns the gateway mux:
// nothing outside this package needs to know the gateway exists.
package api

import (
	"context"
	"net/http"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/handler"
	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

// APIServer adapts the generated service registrations to a route owner.
type APIServer struct {
	handler *handler.APIHandler
}

func New(h *handler.APIHandler) *APIServer {
	return &APIServer{handler: h}
}

func (s *APIServer) Register(mux *http.ServeMux) error {
	gw := runtime.NewServeMux(
		runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.JSONPb{
			// proto3 scalars render even when unset; presence-sensing
			// fields (optional, message) stay hidden until set.
			EmitDefaultValues: true,
		}),
		runtime.WithErrorHandler(apierror.ErrorHandler),
		runtime.WithRoutingErrorHandler(apierror.RoutingErrorHandler),
	)

	// The generated registrars shadow the context they receive with each
	// request's own context, so registration never needs a live one.
	ctx := context.Background()
	if err := apipb.RegisterEchoServiceHandlerServer(ctx, gw, s.handler); err != nil {
		return err
	}
	if err := apipb.RegisterCommentServiceHandlerServer(ctx, gw, s.handler); err != nil {
		return err
	}
	if err := apipb.RegisterFileServiceHandlerServer(ctx, gw, s.handler); err != nil {
		return err
	}
	if err := apipb.RegisterUserServiceHandlerServer(ctx, gw, s.handler); err != nil {
		return err
	}
	if err := apipb.RegisterSettingsServiceHandlerServer(ctx, gw, s.handler); err != nil {
		return err
	}
	if err := apipb.RegisterWebhookServiceHandlerServer(ctx, gw, s.handler); err != nil {
		return err
	}

	// /api/... hits the gateway; the bare /api prefix gets the same envelope
	// instead of the mux's slash redirect.
	mux.Handle("/api/", gw)
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		apierror.Write(w, r, apierror.RouteNotFound())
	})
	return nil
}
