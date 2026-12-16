package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

// Webhooks is the webhooks table. It stores the sealed secret and the event
// filter but never signs, delivers, or generates secrets.
type Webhooks struct{ kernel }

func (r *Webhooks) Create(ctx context.Context, hook entity.Webhook) error {
	events, err := json.Marshal(hook.Events)
	if err != nil {
		return err
	}
	return wrap(r.q.CreateWebhook(ctx, sqlcgen.CreateWebhookParams{
		ID:             hook.ID.String(),
		Name:           hook.Name,
		Url:            hook.URL,
		Secret:         hook.Secret,
		Events:         string(events),
		Enabled:        boolInt(hook.Enabled),
		LastStatusCode: int64(hook.LastStatusCode),
		LastError:      hook.LastError,
		LastAttemptAt:  millis(hook.LastAttemptAt),
		Version:        int64(hook.Version),
		CreatedAt:      hook.CreatedAt.UnixMilli(),
		UpdatedAt:      hook.UpdatedAt.UnixMilli(),
	}))
}

func (r *Webhooks) Get(ctx context.Context, id entity.WebhookID) (entity.Webhook, error) {
	row, err := r.q.GetWebhook(ctx, id.String())
	if err != nil {
		return entity.Webhook{}, wrap(err)
	}
	return webhookFromRow(row)
}

func (r *Webhooks) List(ctx context.Context) ([]entity.Webhook, error) {
	rows, err := r.q.ListWebhooks(ctx)
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]entity.Webhook, 0, len(rows))
	for _, row := range rows {
		hook, err := webhookFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, hook)
	}
	return out, nil
}

func (r *Webhooks) Update(ctx context.Context, hook entity.Webhook) error {
	events, err := json.Marshal(hook.Events)
	if err != nil {
		return err
	}
	rows, err := r.q.UpdateWebhook(ctx, sqlcgen.UpdateWebhookParams{
		Name:      hook.Name,
		Url:       hook.URL,
		Events:    string(events),
		Enabled:   boolInt(hook.Enabled),
		UpdatedAt: hook.UpdatedAt.UnixMilli(),
		ID:        hook.ID.String(),
		Version:   int64(hook.Version),
	})
	if err != nil {
		return wrap(err)
	}
	if rows == 0 {
		return entity.ErrConflict
	}
	return nil
}

func (r *Webhooks) SetSecret(ctx context.Context, id entity.WebhookID, version uint64, sealed string, at time.Time) error {
	rows, err := r.q.UpdateWebhookSecret(ctx, sqlcgen.UpdateWebhookSecretParams{
		Secret:    sealed,
		UpdatedAt: at.UnixMilli(),
		ID:        id.String(),
		Version:   int64(version),
	})
	if err != nil {
		return wrap(err)
	}
	if rows == 0 {
		return entity.ErrConflict
	}
	return nil
}

// UpdateStatus writes only delivery bookkeeping. A concurrent delete makes
// the update a no-op; it is not a delivery failure.

func (r *Webhooks) SetDeliveryStatus(ctx context.Context, id entity.WebhookID, statusCode int32, lastError string, at time.Time) error {
	_, err := r.q.UpdateWebhookStatus(ctx, sqlcgen.UpdateWebhookStatusParams{
		LastStatusCode: int64(statusCode),
		LastError:      lastError,
		LastAttemptAt:  millis(&at),
		ID:             id.String(),
	})
	return wrap(err)
}

func (r *Webhooks) Delete(ctx context.Context, id entity.WebhookID) error {
	rows, err := r.q.DeleteWebhook(ctx, id.String())
	if err != nil {
		return wrap(err)
	}
	if rows == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func webhookFromRow(row sqlcgen.Webhook) (entity.Webhook, error) {
	id, ok := entity.ParseWebhookID(row.ID)
	if !ok {
		return entity.Webhook{}, fmt.Errorf("webhook: invalid stored id %q", row.ID)
	}
	var events []string
	if err := json.Unmarshal([]byte(row.Events), &events); err != nil {
		return entity.Webhook{}, err
	}
	return entity.Webhook{
		Mutable: entity.Mutable[entity.WebhookID]{
			Base:      entity.Base[entity.WebhookID]{ID: id, CreatedAt: time.UnixMilli(row.CreatedAt).UTC()},
			UpdatedAt: time.UnixMilli(row.UpdatedAt).UTC(),
			Version:   uint64(row.Version),
		},
		Name:           row.Name,
		URL:            row.Url,
		Secret:         row.Secret,
		Events:         events,
		Enabled:        row.Enabled != 0,
		LastStatusCode: int32(row.LastStatusCode),
		LastError:      row.LastError,
		LastAttemptAt:  timeOf(row.LastAttemptAt),
	}, nil
}
