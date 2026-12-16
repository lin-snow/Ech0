package webhook

import (
	"github.com/lin-snow/ech0/internal/ratelimit"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// Handler adapts WebhookService to the protobuf WebhookService contract.
type Handler struct {
	apipb.UnimplementedWebhookServiceServer
	svc     *WebhookService
	limiter ratelimit.Limiter
}

func NewHandler(svc *WebhookService, limiter ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, limiter: limiter}
}
