// Package api mounts the gRPC gateway under /api/ and owns the gateway mux:
// nothing outside this package needs to know the gateway exists.
package api

import (
	"context"
	"net/http"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/protobuf/proto"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/features/auth"
	"github.com/lin-snow/ech0/internal/features/comment"
	"github.com/lin-snow/ech0/internal/features/connect"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/internal/features/file"
	"github.com/lin-snow/ech0/internal/features/notification"
	"github.com/lin-snow/ech0/internal/features/proxy"
	"github.com/lin-snow/ech0/internal/features/settings"
	"github.com/lin-snow/ech0/internal/features/user"
	"github.com/lin-snow/ech0/internal/features/webhook"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// Handlers is the set of proto service adapters the gateway serves. Each one
// lives in its feature; this package only wires them to routes.
type Handlers struct {
	Echo     *echo.Handler
	Tag      *echo.TagHandler
	Reaction *echo.ReactionHandler
	Comment  *comment.Handler
	File     *file.Handler
	User     *user.Handler
	Settings *settings.Handler
	Webhook  *webhook.Handler
	Notify   *notification.Handler
	Instance *auth.Handler
	Proxy    *proxy.Handler
	Connect  *connect.Handler
}

// APIServer adapts the generated service registrations to a route owner.
type APIServer struct {
	handlers Handlers
}

func New(h Handlers) *APIServer {
	return &APIServer{handlers: h}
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
		runtime.WithForwardResponseOption(forwardResponse),
	)

	// The generated registrars shadow the context they receive with each
	// request's own context, so registration never needs a live one.
	ctx := context.Background()
	registrars := []struct {
		name string
		fn   func() error
	}{
		{"echo", func() error { return apipb.RegisterEchoServiceHandlerServer(ctx, gw, s.handlers.Echo) }},
		{"tag", func() error { return apipb.RegisterTagServiceHandlerServer(ctx, gw, s.handlers.Tag) }},
		{"reaction", func() error { return apipb.RegisterReactionServiceHandlerServer(ctx, gw, s.handlers.Reaction) }},
		{"comment", func() error { return apipb.RegisterCommentServiceHandlerServer(ctx, gw, s.handlers.Comment) }},
		{"file", func() error { return apipb.RegisterFileServiceHandlerServer(ctx, gw, s.handlers.File) }},
		{"user", func() error { return apipb.RegisterUserServiceHandlerServer(ctx, gw, s.handlers.User) }},
		{"settings", func() error { return apipb.RegisterSettingsServiceHandlerServer(ctx, gw, s.handlers.Settings) }},
		{"webhook", func() error { return apipb.RegisterWebhookServiceHandlerServer(ctx, gw, s.handlers.Webhook) }},
		{"notification", func() error { return apipb.RegisterNotificationServiceHandlerServer(ctx, gw, s.handlers.Notify) }},
		{"instance", func() error { return apipb.RegisterInstanceServiceHandlerServer(ctx, gw, s.handlers.Instance) }},
		{"proxy", func() error { return apipb.RegisterProxyServiceHandlerServer(ctx, gw, s.handlers.Proxy) }},
		{"connect", func() error { return apipb.RegisterConnectServiceHandlerServer(ctx, gw, s.handlers.Connect) }},
	}
	for _, r := range registrars {
		if err := r.fn(); err != nil {
			return err
		}
	}

	// /api/... hits the gateway; the bare /api prefix gets the same envelope
	// instead of the mux's slash redirect.
	mux.Handle("/api/", gw)
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		apierror.Write(w, r, apierror.RouteNotFound())
	})
	return nil
}

// forwardResponse applies response headers a handler cannot set itself. The
// services are registered in-process, so grpc.SetHeader has no transport
// stream; the gateway's forward hook is the supported place for this.
func forwardResponse(_ context.Context, w http.ResponseWriter, resp proto.Message) error {
	if _, ok := resp.(*apipb.ConnectProfile); ok {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	return nil
}
