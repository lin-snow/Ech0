package service_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/secret"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/setting"
)

func newSettingServiceForTest(t *testing.T) (*service.SettingService, *repository.Settings) {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "settings.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	registry, err := setting.DefaultRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	cipher, err := secret.LoadOrCreate(secret.Config{Key: base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32))})
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	store := repository.NewSettings(database.DB())
	svc := service.NewSettingService(registry, setting.NewCodec(cipher), store, service.SettingOptions{
		Now: func() time.Time { return time.Unix(1000, 0) },
	})
	if err := svc.Load(context.Background()); err != nil {
		t.Fatalf("Load: %v", err)
	}
	return svc, store
}

func patch(t *testing.T, body string) map[string]json.RawMessage {
	t.Helper()
	var values map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &values); err != nil {
		t.Fatalf("patch: %v", err)
	}
	return values
}

func TestUpdateSystemAndUnknownField(t *testing.T) {
	svc, _ := newSettingServiceForTest(t)
	ctx := context.Background()

	view, err := svc.Update(ctx, setting.KeySystem, service.SettingUpdateParams{
		Patch:     patch(t, `{"site_title":"Ech0 Test"}`),
		UpdatedBy: "tester",
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if view.Revision != 1 || view.AppliedRevision != 1 || view.Status != setting.StatusApplied {
		t.Fatalf("view = %+v", view)
	}
	if view.AppliedAt == nil {
		t.Fatal("applied_at was not returned for a snapshot-only group")
	}
	if view.Value.(setting.System).SiteTitle != "Ech0 Test" {
		t.Fatalf("value = %+v", view.Value)
	}

	_, err = svc.Update(ctx, setting.KeySystem, service.SettingUpdateParams{
		Patch: patch(t, `{"not_a_field":true}`),
	})
	var validation *setting.ValidationError
	if !errors.As(err, &validation) || validation.Field != "not_a_field" {
		t.Fatalf("unknown field error = %v", err)
	}
}

func TestSecretsAreRedactedPreservedAndCleared(t *testing.T) {
	svc, store := newSettingServiceForTest(t)
	ctx := context.Background()

	view, err := svc.Update(ctx, setting.KeyStorage, service.SettingUpdateParams{Patch: patch(t, `{"secret_key":"s3cr3t"}`)})
	if err != nil {
		t.Fatalf("set secret: %v", err)
	}
	if !view.HasSecret || !view.SecretSet["secret_key"] {
		t.Fatalf("secret metadata = %+v", view)
	}
	if view.Status != setting.StatusPending {
		t.Fatalf("status = %s, want pending", view.Status)
	}
	if view.Value.(setting.Storage).SecretKey != "" {
		t.Fatal("View leaked the secret")
	}
	raw, _ := store.Get(ctx, setting.KeyStorage)
	decoded, err := setting.NewCodec(mustCipher(t)).Decode(mustGroup(t, setting.KeyStorage), raw.Value)
	if err != nil {
		t.Fatalf("decode stored secret: %v", err)
	}
	if decoded.(setting.Storage).SecretKey != "s3cr3t" {
		t.Fatalf("stored secret = %q", decoded.(setting.Storage).SecretKey)
	}

	view, err = svc.Update(ctx, setting.KeyStorage, service.SettingUpdateParams{Patch: patch(t, `{"bucket":"bucket"}`)})
	if err != nil {
		t.Fatalf("preserve secret: %v", err)
	}
	if !view.HasSecret {
		t.Fatal("omitted secret was cleared")
	}

	view, err = svc.Update(ctx, setting.KeyStorage, service.SettingUpdateParams{ClearSecrets: []string{"secret_key"}})
	if err != nil {
		t.Fatalf("clear secret: %v", err)
	}
	if view.HasSecret || view.SecretSet["secret_key"] {
		t.Fatalf("secret was not cleared: %+v", view)
	}
}

func TestClearSecretWinsOverEmptyPatch(t *testing.T) {
	svc, _ := newSettingServiceForTest(t)
	ctx := context.Background()
	if _, err := svc.Update(ctx, setting.KeyComment, service.SettingUpdateParams{Patch: patch(t, `{"smtp_password":"secret"}`)}); err != nil {
		t.Fatalf("set secret: %v", err)
	}
	view, err := svc.Update(ctx, setting.KeyComment, service.SettingUpdateParams{
		Patch:        patch(t, `{"smtp_password":""}`),
		ClearSecrets: []string{"smtp_password"},
	})
	if err != nil {
		t.Fatalf("clear secret: %v", err)
	}
	if view.HasSecret {
		t.Fatal("explicit clear did not win over an empty patch")
	}
}

func TestHotApplyAndFailureStatus(t *testing.T) {
	svc, _ := newSettingServiceForTest(t)
	ctx := context.Background()

	var applied setting.Storage
	svc.SetApplier(setting.KeyStorage, func(_ context.Context, value any) error {
		applied = value.(setting.Storage)
		return nil
	})
	view, err := svc.Update(ctx, setting.KeyStorage, service.SettingUpdateParams{Patch: patch(t, `{"secret_key":"s3cr3t"}`)})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if view.Status != setting.StatusPending {
		t.Fatalf("status before reconcile = %s, want pending", view.Status)
	}
	if err := svc.Reconcile(ctx, setting.KeyStorage); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if applied.SecretKey != "s3cr3t" {
		t.Fatalf("applier saw %+v", applied)
	}
	view, _ = svc.Get(ctx, setting.KeyStorage)
	if view.Status != setting.StatusApplied {
		t.Fatalf("status after reconcile = %s", view.Status)
	}

	boom := errors.New("s3 unavailable")
	svc.SetApplier(setting.KeyStorage, func(context.Context, any) error { return boom })
	if _, err := svc.Update(ctx, setting.KeyStorage, service.SettingUpdateParams{Patch: patch(t, `{"secret_key":"other"}`)}); err != nil {
		t.Fatalf("Update 2: %v", err)
	}
	if err := svc.Reconcile(ctx, setting.KeyStorage); err == nil {
		t.Fatal("Reconcile = nil, want apply failure")
	}
	view, _ = svc.Get(ctx, setting.KeyStorage)
	if view.Status != setting.StatusFailed || view.ApplyError != boom.Error() {
		t.Fatalf("failed view = %+v", view)
	}
}

func TestHotGroupRequiresApplier(t *testing.T) {
	svc, _ := newSettingServiceForTest(t)
	ctx := context.Background()
	if _, err := svc.Update(ctx, setting.KeyStorage, service.SettingUpdateParams{Patch: patch(t, `{"secret_key":"s3cr3t"}`)}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if err := svc.Reconcile(ctx, setting.KeyStorage); !errors.Is(err, setting.ErrNoApplier) {
		t.Fatalf("Reconcile = %v, want ErrNoApplier", err)
	}
	view, _ := svc.Get(ctx, setting.KeyStorage)
	if view.Status != setting.StatusFailed {
		t.Fatalf("status = %s, want failed", view.Status)
	}
}

func TestBootstrapAppliesPendingHotGroup(t *testing.T) {
	svc, _ := newSettingServiceForTest(t)
	ctx := context.Background()
	svc.SetApplier(setting.KeyStorage, func(context.Context, any) error { return nil })
	if _, err := svc.Update(ctx, setting.KeyStorage, service.SettingUpdateParams{Patch: patch(t, `{"secret_key":"s3cr3t"}`)}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if err := svc.Bootstrap(ctx); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	view, _ := svc.Get(ctx, setting.KeyStorage)
	if view.Status != setting.StatusApplied {
		t.Fatalf("status = %s, want applied", view.Status)
	}
}

func mustCipher(t *testing.T) *secret.Cipher {
	t.Helper()
	cipher, err := secret.LoadOrCreate(secret.Config{Key: base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32))})
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	return cipher
}

func mustGroup(t *testing.T, key string) setting.Group {
	t.Helper()
	registry, err := setting.DefaultRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	group, ok := registry.Group(key)
	if !ok {
		t.Fatalf("missing group %s", key)
	}
	return group
}
