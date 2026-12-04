// Package app is the composition root: it constructs every object, assembles
// the dependency graph, and hands the process kernel one flat, ordered list of
// components. It holds no business rules.
package app

import (
	"context"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/lin-snow/ech0/internal/app/lifecycle"
	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/egress"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/repository"
	authserver "github.com/lin-snow/ech0/internal/server/auth"
	"github.com/lin-snow/ech0/internal/server/captcha"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/setting"
	"github.com/lin-snow/ech0/internal/setting/reconciler"
	"github.com/lin-snow/ech0/internal/webhook"
)

// New builds the application graph in dependency order. Construction is
// synchronous and starts no listener; lifecycle.App.Run starts the
// long-running work.
func New(cfg *config.Config) (*lifecycle.App, error) {
	ctx := context.Background()

	var closers []io.Closer
	fail := func(err error) (*lifecycle.App, error) {
		closeAll(closers)
		return nil, err
	}

	database, err := openDatabase(ctx, cfg)
	if err != nil {
		return nil, err
	}
	closers = append(closers, database)

	cipher, err := buildCipher(cfg)
	if err != nil {
		return fail(err)
	}

	settingSvc, instanceSecret, err := buildSettings(ctx, database, cipher)
	if err != nil {
		return fail(err)
	}

	captchaSvc, err := captcha.New(settingSvc)
	if err != nil {
		return fail(err)
	}
	closers = append(closers, captchaSvc)

	stg, storageClosers, err := buildStorage(ctx, cfg, database, settingSvc)
	if err != nil {
		return fail(err)
	}
	closers = append(closers, storageClosers...)
	registerAppliers(settingSvc, stg)
	settingSvc.SetApplier(setting.KeyCaptcha, captchaSvc.Apply)

	// Finish work that a previous process interrupted before serving traffic:
	// the desired snapshot is already published, so an unreconciled row would
	// otherwise stay silently out of sync.
	if err := settingSvc.Bootstrap(ctx); err != nil {
		return fail(fmt.Errorf("settings: bootstrap: %w", err))
	}

	files := repository.NewFiles(database.DB())
	echoes := repository.NewEchoes(database.DB())
	fileSvc := service.NewFileService(stg, files, echoes, cfg.Upload.MaxObjectBytes)
	uploadSvc := service.NewUploadService(fileSvc, filepath.Join(cfg.Data.Path, "uploads"), service.UploadLimits{
		MaxChunkBytes:        cfg.Upload.MaxChunkBytes,
		SessionTTL:           cfg.Upload.SessionTTL,
		SessionsPerUser:      cfg.Upload.SessionsPerUser,
		ReservedBytesPerUser: cfg.Upload.ReservedBytesPerUser,
		ReservedBytesTotal:   cfg.Upload.ReservedBytesTotal,
	})

	webhookRepo := repository.NewWebhooks(database.DB())
	webhookRows, err := webhookRepo.List(ctx)
	if err != nil {
		return fail(fmt.Errorf("webhooks: load: %w", err))
	}
	webhookRegistry := webhook.NewRegistry()
	endpoints, err := webhook.Build(webhookRows, cipher)
	if err != nil {
		return fail(fmt.Errorf("webhooks: build registry: %w", err))
	}
	webhookRegistry.Replace(endpoints)
	webhookGuard := egress.New(egress.Options{AllowPrivate: cfg.Egress.AllowPrivate})
	webhookSender := webhook.NewSender(webhookGuard)
	webhookDispatcher := webhook.NewDispatcher(webhookRegistry, webhookSender, webhookRepo)
	webhookSvc := service.NewWebhookService(webhookRepo, cipher, webhookRegistry, webhookSender, webhookGuard)

	// The bus is declared before every publisher so its drain runs after they
	// have stopped, and before the database closes underneath queued work.
	events, err := buildEvents(cfg, webhookDispatcher)
	if err != nil {
		return fail(err)
	}

	users := repository.NewUsers(database.DB())
	passwords := repository.NewPasswords(database.DB())
	credentials := repository.NewCredentials(database.DB())
	userSvc := service.NewUserService(users, fileSvc, credentials, events.bus)
	authSvc := service.NewAuthService(settingSvc, users, passwords, credentials, events.bus, service.AuthOptions{
		MaxUsers: cfg.Auth.MaxUsers,
	})
	passkeySvc := service.NewPasskeyService(settingSvc, users, repository.NewWebAuthn(database.DB()), authSvc)
	deviceSvc := service.NewDeviceService(settingSvc, repository.NewDeviceCodes(database.DB()), authSvc)
	oauthSvc := service.NewOAuthLoginService(
		settingSvc, users, repository.NewAuthIdentities(database.DB()),
		repository.NewOAuthStates(database.DB()), authSvc,
	)
	apiSvc := service.NewAPIService(settingSvc, userSvc)
	echoSvc := service.NewEchoService(
		echoes,
		repository.NewTags(database.DB()),
		repository.NewReactions(database.DB()),
		files,
		users,
		events.bus,
	)
	commentSvc := service.NewCommentService(
		repository.NewComments(database.DB()),
		echoes,
		users,
		settingSvc,
		captchaSvc,
		service.NewCommentMailer(),
		events.bus,
		instanceSecret,
	)
	apiSvc.SetEcho(echoSvc)
	apiSvc.SetComment(commentSvc)
	apiSvc.SetFiles(fileSvc)
	apiSvc.SetAuth(authSvc, passkeySvc, deviceSvc)
	apiSvc.SetWebhook(webhookSvc)

	policy := maps.Clone(ratelimit.DefaultPolicy)
	policy[ratelimit.ScopePreAuthIP] = ratelimit.Rule{
		Limit:  cfg.RateLimit.PreAuthLimit,
		Window: time.Minute,
	}
	var limiter ratelimit.Limiter
	if cfg.RateLimit.Enabled {
		limiter = ratelimit.NewMemoryLimiter(policy, cfg.RateLimit.Capacity, ratelimit.Options{
			MaxKeyBytes: cfg.RateLimit.MaxKeyBytes,
		})
	}
	trustedProxies, err := clientip.ParseTrustedProxies(cfg.Server.HTTP.TrustedProxies)
	if err != nil {
		return fail(fmt.Errorf("client identity: %w", err))
	}

	authServer := authserver.New(
		authSvc, passkeySvc, deviceSvc, oauthSvc,
		repository.NewOAuthCodes(database.DB()),
		repository.NewOAuthRefreshTokens(database.DB()),
		settingSvc, limiter, cfg.RateLimit.IPv6Prefix, captchaSvc,
	)
	resolver := authn.NewResolver(credentials, authn.NewCookie())

	srv, err := buildHTTP(
		cfg, settingSvc, fileSvc, uploadSvc, apiSvc, authServer, captchaSvc, resolver,
		limiter, trustedProxies, cfg.RateLimit.PreAuth,
	)
	if err != nil {
		return fail(err)
	}

	scheduled, err := buildScheduler(fileSvc, credentials)
	if err != nil {
		return fail(err)
	}

	components := make([]lifecycle.Component, 0, len(closers)+4)
	for _, c := range closers {
		components = append(components, lifecycle.Closer(c))
	}
	components = append(components, events, srv, reconciler.New(settingSvc), scheduled)

	return lifecycle.New(cfg.ShutdownTimeout, components...), nil
}

func closeAll(closers []io.Closer) {
	for _, c := range slices.Backward(closers) {
		_ = c.Close()
	}
}
