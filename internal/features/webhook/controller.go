package webhook

import (
	"context"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func (h *Handler) ListWebhooks(ctx context.Context, _ *apipb.ListWebhooksRequest) (*apipb.ListWebhooksResponse, error) {
	hooks, err := h.svc.List(ctx, authz.ActorFrom(ctx))
	if err != nil {
		return nil, err
	}
	views := make([]*apipb.Webhook, 0, len(hooks))
	for _, hook := range hooks {
		views = append(views, toProtoWebhook(hook))
	}
	return &apipb.ListWebhooksResponse{Webhooks: views}, nil
}

func (h *Handler) GetWebhook(ctx context.Context, req *apipb.GetWebhookRequest) (*apipb.Webhook, error) {
	id, err := webhookID(req.GetId())
	if err != nil {
		return nil, err
	}
	hook, getErr := h.svc.Get(ctx, authz.ActorFrom(ctx), id)
	if getErr != nil {
		return nil, getErr
	}
	return toProtoWebhook(hook), nil
}

func (h *Handler) RegisterWebhook(ctx context.Context, req *apipb.RegisterWebhookRequest) (*apipb.RegisterWebhookResponse, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWebhookUser); err != nil {
		return nil, err
	}
	in := req.GetWebhook()
	hook, secret, err := h.svc.Create(ctx, authz.ActorFrom(ctx), CreateWebhookInput{
		Name:    in.GetLabel(),
		URL:     in.GetUrl(),
		Events:  in.GetEvents(),
		Enabled: in.Enabled,
	})
	if err != nil {
		return nil, err
	}
	return &apipb.RegisterWebhookResponse{Webhook: toProtoWebhook(hook), Secret: secret}, nil
}

func (h *Handler) UpdateWebhook(ctx context.Context, req *apipb.UpdateWebhookRequest) (*apipb.Webhook, error) {
	actor := authz.ActorFrom(ctx)
	in := req.GetWebhook()
	id, err := webhookID(req.GetId())
	if err != nil {
		return nil, err
	}
	current, getErr := h.svc.Get(ctx, actor, id)
	if getErr != nil {
		return nil, getErr
	}
	input := UpdateWebhookInput{
		Name:            current.Name,
		URL:             current.URL,
		Events:          current.Events,
		Enabled:         current.Enabled,
		ExpectedVersion: expectedVersion(versionPtr(in.GetVersion())),
	}
	paths, hadMask := maskPaths(req.GetUpdateMask(), "id", "version", "create_time", "update_time")
	if !hadMask {
		paths = []string{"label", "url", "events", "enabled"}
	}
	if len(paths) == 0 {
		return nil, apierror.InvalidField("update_mask", "no writable fields")
	}
	for _, path := range paths {
		switch path {
		case "label":
			input.Name = in.GetLabel()
		case "url":
			input.URL = in.GetUrl()
		case "events":
			input.Events = in.GetEvents()
		case "enabled":
			input.Enabled = in.GetEnabled()
		default:
			return nil, apierror.InvalidField("update_mask", "unsupported path "+path)
		}
	}
	hook, err := h.svc.Update(ctx, actor, id, input)
	if err != nil {
		return nil, err
	}
	return toProtoWebhook(hook), nil
}

func (h *Handler) DeleteWebhook(ctx context.Context, req *apipb.DeleteWebhookRequest) (*emptypb.Empty, error) {
	id, err := webhookID(req.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.svc.Delete(ctx, authz.ActorFrom(ctx), id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *Handler) TestWebhook(ctx context.Context, req *apipb.TestWebhookRequest) (*apipb.TestWebhookResponse, error) {
	if err := ratelimit.Charge(ctx, h.limiter, ratelimit.ScopeWebhookUser); err != nil {
		return nil, err
	}
	id, err := webhookID(req.GetId())
	if err != nil {
		return nil, err
	}
	result, err := h.svc.Test(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return &apipb.TestWebhookResponse{
		Ok:           result.OK,
		StatusCode:   result.StatusCode,
		Latency:      durationpb.New(time.Duration(result.LatencyMS) * time.Millisecond),
		ErrorMessage: result.Error,
	}, nil
}

func (h *Handler) RotateWebhookSecret(ctx context.Context, req *apipb.RotateWebhookSecretRequest) (*apipb.RotateWebhookSecretResponse, error) {
	id, err := webhookID(req.GetId())
	if err != nil {
		return nil, err
	}
	secret, err := h.svc.RotateSecret(ctx, authz.ActorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return &apipb.RotateWebhookSecretResponse{Secret: secret}, nil
}

// webhookID validates a prefixed webhook id.
func webhookID(id string) (entity.WebhookID, error) {
	return parseWebhookID(strings.TrimSpace(id))
}
