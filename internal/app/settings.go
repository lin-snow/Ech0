package app

import (
	"context"
	"fmt"

	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/features/settings"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/secret"
	"github.com/lin-snow/ech0/internal/setting"
)

// buildSettings constructs the settings use cases and publishes the desired
// snapshot. Loading here, not in the worker, because storage mounting reads the
// snapshot during construction.
func buildSettings(ctx context.Context, store *repository.Store, cipher *secret.Cipher) (*settings.SettingService, error) {
	registry, err := setting.DefaultRegistry()
	if err != nil {
		return nil, fmt.Errorf("settings: registry: %w", err)
	}
	settingSvc := settings.NewSettingService(registry, setting.NewCodec(cipher), store.Settings, settings.SettingOptions{})
	if err := settingSvc.Load(ctx); err != nil {
		return nil, fmt.Errorf("settings: load: %w", err)
	}
	return settingSvc, nil
}

func buildCipher(cfg *config.Config) (*secret.Cipher, error) {
	return secret.LoadOrCreate(secret.Config{
		Key:     cfg.Secret.Key,
		KeyFile: cfg.Secret.KeyFile,
		DataDir: cfg.Data.Path,
	})
}
