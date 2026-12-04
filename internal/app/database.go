package app

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/lin-snow/ech0/internal/config"
	"github.com/lin-snow/ech0/internal/db"
)

func openDatabase(ctx context.Context, cfg *config.Config) (*db.DB, error) {
	database, err := db.Open(ctx, db.Config{Path: filepath.Join(cfg.Data.Path, cfg.Database.SQLite)})
	if err != nil {
		return nil, fmt.Errorf("db: %w", err)
	}
	return database, nil
}
