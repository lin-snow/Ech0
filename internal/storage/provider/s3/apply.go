package s3

import (
	"context"
	"errors"
	"fmt"

	"github.com/lin-snow/ech0/internal/storage"
)

// Mount builds the S3 provider from cfg and registers it. A disabled mount
// stays registered so existing objects remain readable, but it refuses new
// reservations.
func Mount(ctx context.Context, stg *storage.Storage, cfg Config) error {
	if cfg.Bucket == "" || cfg.Endpoint == "" {
		if cfg.Enabled {
			return errors.New("storage: bucket and endpoint are required when enabled")
		}
		return nil
	}
	fs, err := New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("storage s3: %w", err)
	}
	if err := stg.SetFS(fs, cfg.Enabled); err != nil {
		_ = fs.Close()
		return fmt.Errorf("storage s3 register: %w", err)
	}
	return nil
}

// Apply reconciles the S3 mount. It is idempotent: the same config can be
// applied repeatedly without changing the visible mount state.
func Apply(ctx context.Context, stg *storage.Storage, cfg Config) error {
	if !cfg.Enabled {
		if err := stg.SetEnabled(cfg.ID, false); err != nil && !errors.Is(err, storage.ErrFSNotFound) {
			return err
		}
		return nil
	}
	return Mount(ctx, stg, cfg)
}
