package repository

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
)

func TestWebhookCRUDAndStatus(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, db.Config{Path: filepath.Join(t.TempDir(), "webhooks.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	repo := NewStore(database.DB()).Webhooks

	now := time.Now().UTC()
	id := entity.NewWebhookID()
	hook := entity.Webhook{
		Mutable: entity.Mutable[entity.WebhookID]{
			Base:      entity.Base[entity.WebhookID]{ID: id, CreatedAt: now},
			UpdatedAt: now,
			Version:   1,
		},
		Name:    "Alerts",
		URL:     "https://example.com/hook",
		Secret:  "sealed-one",
		Events:  []string{"echo.created"},
		Enabled: true,
	}
	if err := repo.Create(ctx, hook); err != nil {
		t.Fatal(err)
	}

	got, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != hook.Name || got.URL != hook.URL || !got.Enabled || got.Version != 1 {
		t.Fatalf("created = %+v", got)
	}
	if len(got.Events) != 1 || got.Events[0] != "echo.created" {
		t.Fatalf("events = %v", got.Events)
	}

	got.Name = "Alerts 2"
	got.Enabled = false
	got.UpdatedAt = now.Add(time.Minute)
	if err := repo.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	got, err = repo.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Alerts 2" || got.Enabled || got.Version != 2 {
		t.Fatalf("updated = %+v", got)
	}

	if err := repo.SetSecret(ctx, id, got.Version, "sealed-two", now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	got, err = repo.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Secret != "sealed-two" || got.Version != 3 {
		t.Fatalf("rotated = %+v", got)
	}

	statusAt := now.Add(3 * time.Minute)
	if err := repo.SetDeliveryStatus(ctx, id, 204, "", statusAt); err != nil {
		t.Fatal(err)
	}
	got, err = repo.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastStatusCode != 204 || got.Version != 3 || got.LastAttemptAt == nil || got.LastAttemptAt.UnixMilli() != statusAt.UnixMilli() {
		t.Fatalf("status = %+v", got)
	}

	if err := repo.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, id); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("get after delete: %v", err)
	}
}
