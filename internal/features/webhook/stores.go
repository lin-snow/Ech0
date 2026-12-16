package webhook

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

// WebhookStore is the persistence surface the webhook use cases need.
type WebhookStore interface {
	Create(ctx context.Context, hook entity.Webhook) error
	Get(ctx context.Context, id entity.WebhookID) (entity.Webhook, error)
	List(ctx context.Context) ([]entity.Webhook, error)
	Update(ctx context.Context, hook entity.Webhook) error
	SetSecret(ctx context.Context, id entity.WebhookID, version uint64, sealed string, at time.Time) error
	Delete(ctx context.Context, id entity.WebhookID) error
}
