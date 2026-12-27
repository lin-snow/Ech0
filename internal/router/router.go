// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package router

import (
	"github.com/gin-gonic/gin"
	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/handler"
	"github.com/lin-snow/ech0/internal/mcp"
	"github.com/lin-snow/ech0/internal/middleware"
	openapiCatalog "github.com/lin-snow/ech0/internal/openapi/catalog"
	authService "github.com/lin-snow/ech0/internal/service/auth"
	"github.com/lin-snow/ech0/internal/storage"
)

type AppRouterGroup struct {
	ResourceGroup           *gin.RouterGroup
	PublicRouterGroup       *gin.RouterGroup
	AuthRouterGroup         *gin.RouterGroup
	OptionalAuthRouterGroup *gin.RouterGroup
	WSRouterGroup           *gin.RouterGroup
	MCPRouterGroup          *gin.RouterGroup
}

func SetupRouter(r *gin.Engine, h *handler.Bundle, mwDeps *middleware.Deps) {
	setupTemplateRoutes(r, h)
	setupStaticFiles(r)
	setupMiddleware(r)
	catalogState := newCatalogState()
	r.Use(catalogState.middleware())
	groups := setupRouterGroup(r, mwDeps)
	api := setupHumaAPI(r, mwDeps.Limiter)

	revoker := revokerOf(mwDeps)
	setupResourceRoutes(groups, h)
	setupConnectV1Routes(groups, h)
	setupAuthRoutes(groups, h)
	setupCommentRoutes(groups, h)
	setupFileRoutes(groups, h)
	setupDashboardRoutes(groups, h, revoker)
	setupCopilotRoutes(groups, h)
	registerOperations(api, h, revoker)
	setupMigrationRoutes(groups, h)
	setupMCPRoutes(groups, h)
	setupOAuthServerRoutes(r, groups, h)

	catalogState.build(api)
	r.GET("/api"+openapiCatalog.RoutePath, catalogState.handle)
}

// setupStaticFiles serves uploaded media straight off disk. It is deliberately
// registered outside every API group and without the request budget: media
// delivery is bandwidth-bounded by the object itself, and the route only
// exposes the media prefixes (never artifacts, never listings).
func setupStaticFiles(r *gin.Engine) {
	root := config.Config().Storage.DataRoot
	if root == "" {
		root = "data/files"
	}
	registerStaticFiles(r, root)
}

// registerStaticFiles mounts the unauthenticated media route. Only the storage
// schema's category directories are served; directories themselves and any
// other path under the root answer 404.
func registerStaticFiles(r *gin.Engine, root string) {
	r.Group("api/files", middleware.StaticFileSecurity()).StaticFS("/", storage.NewPublicFS(root))
}

func revokerOf(mwDeps *middleware.Deps) authService.TokenRevoker {
	if mwDeps != nil {
		return mwDeps.TokenRevoker
	}
	return nil
}

func setupRouterGroup(r *gin.Engine, mwDeps *middleware.Deps) *AppRouterGroup {
	revoker := revokerOf(mwDeps)

	budget := middleware.Budget(mwDeps.Limiter)

	resource := r.Group("/")
	public := r.Group("/api")
	public.Use(budget)
	auth := r.Group("/api")
	auth.Use(middleware.NoCache(), middleware.RequireAuth(revoker), budget)
	optionalAuth := r.Group("/api")
	optionalAuth.Use(middleware.NoCache(), middleware.OptionalAuth(revoker), budget)
	ws := r.Group("/ws")
	mcpGroup := r.Group(mcp.MCPEndpointPath)
	mcpGroup.Use(
		middleware.NoCache(),
		middleware.RequireAuthWithChallenge(
			revoker,
			middleware.ResourceMetadataChallenge("/.well-known/oauth-protected-resource/mcp"),
		),
		budget,
	)
	return &AppRouterGroup{
		ResourceGroup:           resource,
		PublicRouterGroup:       public,
		AuthRouterGroup:         auth,
		OptionalAuthRouterGroup: optionalAuth,
		WSRouterGroup:           ws,
		MCPRouterGroup:          mcpGroup,
	}
}
