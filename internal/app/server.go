package app

import (
	"fmt"
	"net/netip"

	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/handler"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/server"
	authserver "github.com/lin-snow/ech0/internal/server/auth"
	fileserver "github.com/lin-snow/ech0/internal/server/files"
	"github.com/lin-snow/ech0/internal/server/mcp"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/setting"
)

func buildHTTP(
	cfg *config.Config,
	settingSvc *service.SettingService,
	fileSvc *service.FileService,
	uploadSvc *service.UploadService,
	apiSvc *service.APIService,
	authSvc *authserver.Server,
	captchaSvc server.Module,
	resolver *authn.Resolver,
	limiter ratelimit.Limiter,
	trustedProxies []netip.Prefix,
	preAuth bool,
) (*server.Server, error) {
	origin := ""
	if system, ok := setting.Value[setting.System](settingSvc.Snapshot(), setting.KeySystem); ok {
		origin = system.ServerURL
	}
	apiHandler := handler.NewAPIHandler(apiSvc, limiter)
	fileServer := fileserver.NewModule(fileserver.Module{
		Files:   fileSvc,
		Uploads: uploadSvc,
		Limits: fileserver.Limits{
			MaxMultipartBytes:    cfg.Upload.MaxMultipartBytes,
			MultipartMemoryBytes: cfg.Upload.MultipartMemoryBytes,
			MaxChunkBytes:        cfg.Upload.MaxChunkBytes,
		},
	}, limiter)
	router, err := server.NewRouter(
		apiHandler, mcp.New(apiHandler, settingSvc), fileServer, authSvc, captchaSvc, resolver, origin,
		server.RateLimitOptions{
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
