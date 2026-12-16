package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"

	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/egress"
	"github.com/lin-snow/ech0/internal/features/settings"
	"github.com/lin-snow/ech0/internal/setting"
	"github.com/lin-snow/ech0/internal/storage"
	"github.com/lin-snow/ech0/internal/storage/provider/blob"
	"github.com/lin-snow/ech0/internal/storage/provider/local"
	"github.com/lin-snow/ech0/internal/storage/provider/s3"
)

func buildStorage(ctx context.Context, cfg *config.Config, database *db.DB, settingSvc *settings.SettingService, egressMgr *egress.Manager) (*storage.Storage, []io.Closer, error) {
	disk, err := local.New(local.Config{ID: "local", Root: filepath.Join(cfg.Data.Path, "files")})
	if err != nil {
		return nil, nil, fmt.Errorf("storage local: %w", err)
	}

	store, err := blob.New(ctx, blob.Config{
		ID:      "blob",
		DB:      database.DB(),
		Dialect: blob.DialectSQLite,
	})
	if err != nil {
		_ = disk.Close()
		return nil, nil, fmt.Errorf("storage blob: %w", err)
	}

	stg, err := storage.New(disk, store)
	if err != nil {
		_ = store.Close()
		_ = disk.Close()
		return nil, nil, fmt.Errorf("storage: %w", err)
	}
	s3Cfg, ok := setting.Value[setting.S3](settingSvc.Snapshot(), setting.KeyS3)
	if !ok {
		_ = store.Close()
		_ = disk.Close()
		return nil, nil, errors.New("settings: s3 group not loaded")
	}
	if err := s3.Mount(ctx, stg, s3Config(s3Cfg, egressMgr.Client(egress.ProfileS3))); err != nil {
		_ = store.Close()
		_ = disk.Close()
		return nil, nil, err
	}
	return stg, []io.Closer{disk, store}, nil
}

func registerAppliers(svc *settings.SettingService, stg *storage.Storage, egressMgr *egress.Manager) {
	svc.SetApplier(setting.KeyS3, func(ctx context.Context, value any) error {
		cfg, ok := value.(setting.S3)
		if !ok {
			return fmt.Errorf("storage: unexpected setting type %T", value)
		}
		return s3.Apply(ctx, stg, s3Config(cfg, egressMgr.Client(egress.ProfileS3)))
	})
}

func s3Config(cfg setting.S3, client *http.Client) s3.Config {
	var pathStyle *bool
	if cfg.ForcePathStyle {
		pathStyle = &cfg.ForcePathStyle
	}
	return s3.Config{
		ID:            "s3",
		Label:         "S3",
		Bucket:        cfg.Bucket,
		Region:        cfg.Region,
		Endpoint:      cfg.Endpoint,
		PathStyle:     pathStyle,
		AccessKey:     cfg.AccessKey,
		SecretKey:     cfg.SecretKey,
		MaxObjectSize: 0,
		Enabled:       cfg.Enabled,
		HTTPClient:    client,
	}
}
