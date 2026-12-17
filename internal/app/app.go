// Package app is the composition root: it constructs every object, assembles
// the dependency graph, and hands the process kernel one flat, ordered list of
// components. It holds no business rules.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/lin-snow/ech0/internal/app/lifecycle"
	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/egress"
	"github.com/lin-snow/ech0/internal/entity"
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
	"github.com/lin-snow/ech0/internal/mail"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/scheduler/task"
	"github.com/lin-snow/ech0/internal/secret"
	"github.com/lin-snow/ech0/internal/server/api"
	"github.com/lin-snow/ech0/internal/server/captcha"
	"github.com/lin-snow/ech0/internal/setting"
	"github.com/lin-snow/ech0/internal/setting/reconciler"
	"github.com/lin-snow/ech0/internal/visitor"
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

	store := repository.NewStore(database.DB())

	cipher, err := buildCipher(cfg)
	if err != nil {
		return fail(err)
	}

	settingSvc, err := buildSettings(ctx, store, cipher)
	if err != nil {
		return fail(err)
	}

	egressMgr, err := buildEgress(cfg, settingSvc)
	if err != nil {
		return fail(err)
	}
	closers = append(closers, egressMgr)

	captchaSvc, err := captcha.New(settingSvc)
	if err != nil {
		return fail(err)
	}
	closers = append(closers, captchaSvc)

	stg, storageClosers, err := buildStorage(ctx, cfg, database, settingSvc, egressMgr)
	if err != nil {
		return fail(err)
	}
	closers = append(closers, storageClosers...)
	registerAppliers(settingSvc, stg, egressMgr)
	registerEgressApplier(settingSvc, egressMgr)
	settingSvc.SetApplier(setting.KeyCaptcha, captchaSvc.Apply)

	// Finish work that a previous process interrupted before serving traffic:
	// the desired snapshot is already published, so an unreconciled row would
	// otherwise stay silently out of sync.
	if err := settingSvc.Bootstrap(ctx); err != nil {
		return fail(fmt.Errorf("settings: bootstrap: %w", err))
	}

	files := store.Files
	echoes := store.Echoes
	fileSvc := file.NewFileService(stg, files, echoes, cfg.Upload.MaxObjectBytes, cfg.Upload.OrphanRetention)
	fileSvc.SetDefaultStorage(func() string {
		value, ok := setting.Value[setting.Storage](settingSvc.Snapshot(), setting.KeyStorage)
		if !ok {
			return ""
		}
		return value.Default
	})
	uploadSvc := file.NewUploadService(fileSvc, filepath.Join(cfg.Data.Path, cfg.Upload.TempDir), file.UploadLimits{
		MaxChunkBytes:        cfg.Upload.MaxChunkBytes,
		SessionTTL:           cfg.Upload.SessionTTL,
		SessionsPerUser:      cfg.Upload.SessionsPerUser,
		ReservedBytesPerUser: cfg.Upload.ReservedBytesPerUser,
		ReservedBytesTotal:   cfg.Upload.ReservedBytesTotal,
	})

	webhookRepo := store.Webhooks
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
	webhookSender := webhook.NewSenderWithClient(egressMgr.Client(egress.ProfileWebhook))
	webhookDispatcher := webhook.NewDispatcher(webhookRegistry, webhookSender, webhookRepo)
	webhookSvc := webhook.NewWebhookService(webhookRepo, cipher, webhookRegistry, webhookSender, egressMgr)

	users := store.Users
	mailSender := mail.NewSender(settingSvc)
	notificationSvc := notification.NewService(
		store.Notifications,
		users,
		settingSvc,
		notification.NewRegistry(notification.NewEmailChannel(mailSender, settingSvc)),
		mailSender,
	)
	notificationDispatcher := notification.NewDispatcher(notificationSvc, users)

	// The bus is declared before every publisher so its drain runs after they
	// have stopped, and before the database closes underneath queued work.
	events, err := buildEvents(cfg, webhookDispatcher, notificationDispatcher)
	if err != nil {
		return fail(err)
	}

	passwords := store.Passwords
	credentials := store.Credentials
	userSvc := user.NewUserService(users, fileSvc, credentials, events.bus)
	authSvc := auth.NewAuthService(settingSvc, users, passwords, credentials, store.Setup, events.bus, auth.AuthOptions{
		MaxUsers: cfg.Auth.MaxUsers,
	})
	initialized, err := store.Setup.Initialized(ctx)
	if err != nil {
		return fail(fmt.Errorf("setup: read flag: %w", err))
	}
	if initialized {
		if _, ownerErr := users.GetOwner(ctx); errors.Is(ownerErr, entity.ErrNotFound) {
			slog.Error("setup marked complete but no owner exists; the instance cannot be claimed",
				"recovery", "set ECH0_RESET_SETUP=1 or delete the app_kv setup row")
		} else if ownerErr != nil {
			return fail(fmt.Errorf("setup: check owner: %w", ownerErr))
		}
	}
	passkeySvc := auth.NewPasskeyService(settingSvc, users, store.WebAuthn, authSvc)
	deviceSvc := auth.NewDeviceService(settingSvc, store.DeviceCodes, authSvc)
	oauthSvc := auth.NewOAuthLoginService(
		settingSvc, users, store.AuthIdentities, store.WebAuthn, store.OAuthStates, authSvc,
		egressMgr.Client(egress.ProfileDefault),
	)
	echoSvc := echo.NewEchoService(
		echoes,
		store.Tags,
		store.Reactions,
		store.Likes,
		store.Comments,
		files,
		users,
		events.bus,
	)
	commentSignKey, err := cipher.DeriveKey(secret.PurposeCommentForm)
	if err != nil {
		return fail(fmt.Errorf("comment signing key: %w", err))
	}
	visitorSignKey, err := cipher.DeriveKey(secret.PurposeVisitor)
	if err != nil {
		return fail(fmt.Errorf("visitor signing key: %w", err))
	}
	visitorSigner := visitor.New(visitorSignKey)
	commentSvc := comment.NewCommentService(
		store.Comments,
		echoes,
		users,
		settingSvc,
		captchaSvc,
		events.bus,
		commentSignKey,
	)
	proxySvc := proxy.NewService(egressMgr, settingSvc, cfg)
	connectSvc := connect.NewService(
		store.ConnectPeers,
		store.KV,
		settingSvc,
		egressMgr,
		connect.NewProfileClient(egressMgr.Client(egress.ProfileConnect)),
	)
	connectFeed := connect.NewFeed(store.ConnectPeers, egressMgr)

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
	authHandler := auth.NewHandler(authSvc, limiter)
	handlers := api.Handlers{
		Echo:     echo.NewHandler(echoSvc, limiter),
		Tag:      echo.NewTagHandler(echoSvc, limiter),
		Reaction: echo.NewReactionHandler(echoSvc),
		Comment:  comment.NewHandler(commentSvc, limiter),
		File:     file.NewHandler(fileSvc),
		User:     user.NewHandler(userSvc),
		Settings: settings.NewHandler(settingSvc, fileSvc),
		Webhook:  webhook.NewHandler(webhookSvc, limiter),
		Notify:   notification.NewHandler(notificationSvc),
		Instance: authHandler,
		Proxy:    proxy.NewHandler(proxySvc),
		Connect:  connect.NewHandler(connectSvc, connectFeed, limiter),
	}

	trustedProxies, err := clientip.ParseTrustedProxies(cfg.Server.HTTP.TrustedProxies)
	if err != nil {
		return fail(fmt.Errorf("client identity: %w", err))
	}

	cimdProfile := egress.ProfileCIMD
	if cfg.Egress.ProxyUntrusted {
		cimdProfile = egress.ProfileCIMDProxied
	}
	authServer := auth.New(
		authSvc, passkeySvc, deviceSvc, oauthSvc,
		auth.NewOAuthGrantService(store.OAuthCodes, store.OAuthRefreshTokens),
		settingSvc, limiter, cfg.RateLimit.IPv6Prefix, captchaSvc,
		egressMgr.Client(cimdProfile),
	)
	resolver := authn.NewResolver(credentials, authn.NewCookie())

	srv, err := buildHTTP(
		cfg, handlers, settingSvc, fileSvc, uploadSvc, authServer, authSvc, echoSvc, captchaSvc, resolver,
		visitorSigner, limiter, trustedProxies, cfg.RateLimit.PreAuth,
	)
	if err != nil {
		return fail(err)
	}

	scheduled, err := buildScheduler(fileSvc, task.State{
		Credentials:        store.Credentials,
		OAuthCodes:         store.OAuthCodes,
		OAuthStates:        store.OAuthStates,
		OAuthRefreshTokens: store.OAuthRefreshTokens,
		DeviceCodes:        store.DeviceCodes,
		WebAuthn:           store.WebAuthn,
		KV:                 store.KV,
	}, notificationSvc, cfg.Upload.OrphanRetention)
	if err != nil {
		return fail(err)
	}

	components := make([]lifecycle.Component, 0, len(closers)+4)
	for _, c := range closers {
		components = append(components, lifecycle.Closer(c))
	}
	components = append(components, events, srv, reconciler.New(settingSvc), scheduled)

	return lifecycle.New(cfg.App.ShutdownTimeout, components...), nil
}

func closeAll(closers []io.Closer) {
	for _, c := range slices.Backward(closers) {
		_ = c.Close()
	}
}
