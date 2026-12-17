package app

import (
	"fmt"
	"net/netip"

	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/features/auth"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/internal/features/file"
	"github.com/lin-snow/ech0/internal/features/settings"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/server"
	"github.com/lin-snow/ech0/internal/server/api"
	"github.com/lin-snow/ech0/internal/server/mcp"
	"github.com/lin-snow/ech0/internal/server/resources"
	"github.com/lin-snow/ech0/internal/server/web"
	"github.com/lin-snow/ech0/internal/setting"
	"github.com/lin-snow/ech0/internal/visitor"
)

func buildHTTP(
	cfg *config.Config,
	handlers api.Handlers,
	settingSvc *settings.SettingService,
	fileSvc *file.FileService,
	uploadSvc *file.UploadService,
	authSvc *auth.Server,
	authService *auth.AuthService,
	echoSvc *echo.EchoService,
	captchaSvc server.Module,
	resolver *authn.Resolver,
	visitorSigner *visitor.Signer,
	limiter ratelimit.Limiter,
	trustedProxies []netip.Prefix,
	preAuth bool,
) (*server.Server, error) {
	origin := ""
	if system, ok := setting.Value[setting.System](settingSvc.Snapshot(), setting.KeySystem); ok {
		origin = system.ServerURL
	}
	fileServer := file.NewServer(file.RouteSet{
		Files:   fileSvc,
		Uploads: uploadSvc,
		Limits: file.Limits{
			MaxMultipartBytes:    cfg.Upload.MaxMultipartBytes,
			MultipartMemoryBytes: cfg.Upload.MultipartMemoryBytes,
			MaxChunkBytes:        cfg.Upload.MaxChunkBytes,
		},
	}, limiter)
	// The SPA fallback and the feed both render the public head, which needs
	// the site origin and the setup gate.
	webSvc := web.New(web.NewHead(settingSvc, authService, echoSvc).Meta)
	router, err := server.NewRouter(
		handlers,
		mcp.New(mcp.Handlers{
			Echo:    handlers.Echo,
			Tag:     handlers.Tag,
			Comment: handlers.Comment,
			File:    handlers.File,
			User:    handlers.User,
			Webhook: handlers.Webhook,
		}, settingSvc, authService),
		fileServer, authSvc, captchaSvc,
		resources.New(echoSvc, settingSvc, authService), webSvc,
		resolver, visitorSigner, origin, server.RateLimitOptions{
			Limiter:        limiter,
			TrustedProxies: trustedProxies,
			IPv6Prefix:     cfg.RateLimit.IPv6Prefix,
			PreAuth:        preAuth,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("router: %w", err)
	}
	return server.New(server.Config{Addr: cfg.Server.HTTP.Addr()}, router), nil
}
