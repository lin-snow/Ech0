package handler

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/service"
	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

func (h *APIHandler) ListWebhooks(ctx context.Context, _ *apipb.ListWebhooksRequest) (*apipb.ListWebhooksResponse, error) {
	webhooks, err := h.webhookService().List(ctx, actorFrom(ctx))
	if err != nil {
		return nil, err
	}
	items := make([]*apipb.Webhook, 0, len(webhooks))
	for _, hook := range webhooks {
		items = append(items, webhookView(hook))
	}
	return &apipb.ListWebhooksResponse{Items: items}, nil
}

func (h *APIHandler) CreateWebhook(ctx context.Context, req *apipb.CreateWebhookRequest) (*apipb.CreateWebhookResponse, error) {
	if err := h.limitWebhook(ctx); err != nil {
		return nil, err
	}
	hook, secret, err := h.webhookService().Create(ctx, actorFrom(ctx), service.CreateWebhookInput{
		Name:    req.GetName(),
		URL:     req.GetUrl(),
		Events:  req.GetEvents(),
		Enabled: req.Enabled,
	})
	if err != nil {
		return nil, err
	}
	return &apipb.CreateWebhookResponse{Webhook: webhookView(hook), Secret: secret}, nil
}

func (h *APIHandler) UpdateWebhook(ctx context.Context, req *apipb.UpdateWebhookRequest) (*apipb.UpdateWebhookResponse, error) {
	id, err := parseWebhookID(req.GetId())
	if err != nil {
		return nil, err
	}
	hook, err := h.webhookService().Update(ctx, actorFrom(ctx), id, service.UpdateWebhookInput{
		Name:            req.GetName(),
		URL:             req.GetUrl(),
		Events:          req.GetEvents(),
		Enabled:         req.GetEnabled(),
		ExpectedVersion: req.ExpectedVersion,
	})
	if err != nil {
		return nil, err
	}
	return &apipb.UpdateWebhookResponse{Webhook: webhookView(hook)}, nil
}

func (h *APIHandler) DeleteWebhook(ctx context.Context, req *apipb.DeleteWebhookRequest) (*emptypb.Empty, error) {
	id, err := parseWebhookID(req.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.webhookService().Delete(ctx, actorFrom(ctx), id); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *APIHandler) TestWebhook(ctx context.Context, req *apipb.TestWebhookRequest) (*apipb.TestWebhookResponse, error) {
	if err := h.limitWebhook(ctx); err != nil {
		return nil, err
	}
	id, err := parseWebhookID(req.GetId())
	if err != nil {
		return nil, err
	}
	result, err := h.webhookService().Test(ctx, actorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return &apipb.TestWebhookResponse{
		Ok:         result.OK,
		StatusCode: result.StatusCode,
		LatencyMs:  result.LatencyMS,
		Error:      result.Error,
	}, nil
}

func (h *APIHandler) RotateWebhookSecret(ctx context.Context, req *apipb.RotateWebhookSecretRequest) (*apipb.RotateWebhookSecretResponse, error) {
	id, err := parseWebhookID(req.GetId())
	if err != nil {
		return nil, err
	}
	secret, err := h.webhookService().RotateSecret(ctx, actorFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	return &apipb.RotateWebhookSecretResponse{Secret: secret}, nil
}

func (h *APIHandler) webhookService() *service.WebhookService {
	if h == nil || h.svc == nil {
		return nil
	}
	return h.svc.Webhook()
}

func parseWebhookID(raw string) (entity.WebhookID, error) {
	id, ok := entity.ParseWebhookID(raw)
	if !ok {
		return entity.WebhookID{}, apierror.InvalidField("id", "must be a webhook id")
	}
	return id, nil
}

func webhookView(hook entity.Webhook) *apipb.Webhook {
	view := &apipb.Webhook{
		Id:         hook.ID.Format(),
		Name:       hook.Name,
		Url:        hook.URL,
		Events:     hook.Events,
		Enabled:    hook.Enabled,
		LastStatus: hook.LastStatus,
		LastError:  hook.LastError,
		CreatedAt:  timestamppb.New(hook.CreatedAt),
		UpdatedAt:  timestamppb.New(hook.UpdatedAt),
		Version:    hook.Version,
	}
	if hook.LastAttemptAt != nil {
		view.LastAttemptAt = timestamppb.New(*hook.LastAttemptAt)
	}
	return view
}
