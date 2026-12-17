package auth

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/clientip"
	"github.com/lin-snow/ech0/internal/ratelimit"
	"github.com/lin-snow/ech0/internal/version"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// Handler adapts InstanceService: the running binary's identity, whether the
// instance has been claimed, and the claim itself. Every other auth endpoint is
// a hand-written HTTP route on Server.
type Handler struct {
	apipb.UnimplementedInstanceServiceServer
	svc     *AuthService
	limiter ratelimit.Limiter
}

func NewHandler(svc *AuthService, limiter ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, limiter: limiter}
}

// GetInstance reports the running binary's build identity and whether the
// instance has been claimed. Build values are compile-time; the flag is one
// indexed read.
func (h *Handler) GetInstance(ctx context.Context, _ *apipb.GetInstanceRequest) (*apipb.Instance, error) {
	initialized, err := h.svc.SetupStatus(ctx)
	if err != nil {
		return nil, err
	}
	info := version.Get()
	out := &apipb.Instance{
		ReleaseVersion: info.Version,
		Commit:         info.Commit,
		GoVersion:      info.GoVersion,
		Os:             info.OS,
		Arch:           info.Arch,
		Initialized:    initialized,
	}
	if built, err := time.Parse(time.RFC3339, info.BuildDate); err == nil {
		out.BuildTime = timestamppb.New(built)
	}
	return out, nil
}

// InitializeInstance performs the one-time claim: create the owner and apply
// the initial settings.
func (h *Handler) InitializeInstance(ctx context.Context, req *apipb.InitializeInstanceRequest) (*apipb.InitializeInstanceResponse, error) {
	if err := h.limitSetup(ctx); err != nil {
		return nil, err
	}
	result, err := h.svc.Setup(ctx, SetupInput{
		Username:      req.GetUsername(),
		Password:      req.GetPassword(),
		Email:         req.GetEmail(),
		SiteTitle:     req.GetSiteTitle(),
		ServerURL:     req.GetServerUrl(),
		Locale:        req.GetLocale(),
		AllowRegister: req.GetAllowRegister(),
	})
	if err != nil {
		return nil, err
	}
	return &apipb.InitializeInstanceResponse{
		Owner:           toProtoUser(result.User),
		SettingsApplied: result.SettingsApplied,
	}, nil
}

// limitSetup charges the anonymous setup budget before the claim parses input
// or runs Argon2. The resolved client address travels in the request context.
func (h *Handler) limitSetup(ctx context.Context) error {
	if h.limiter == nil {
		return nil
	}
	key, ok := clientip.RateKeyFromContext(ctx)
	if !ok {
		return nil
	}
	decision := h.limiter.Consume(ratelimit.ScopeSetupIP, key, 1)
	if !decision.Allowed {
		return apierror.RateLimited(decision.RetryAfter, decision.Metadata())
	}
	return nil
}
