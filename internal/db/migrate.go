package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
)

// Migrations are forward-only numbered files. Each one runs in its own
// transaction and is recorded by file name; replaying a migration is a no-op.
// SQLite and Postgres keep separate directories because DDL types differ, so
// the schema a dialect sees is exactly the one it was written for.
//
// latest/LATEST.sql describes a brand-new database. When schema_migrations is
// empty it is applied in one transaction and its `-- covers:` versions are
// stamped, so a fresh install skips replaying history. migrate_test.go proves
// it yields the same schema as replaying every numbered file.
//
//go:embed migrations/sqlite/*.sql migrations/sqlite/latest/*.sql
var sqliteSchema embed.FS

const (
	sqliteSchemaDir = "migrations/sqlite"
	latestFile      = "latest/LATEST.sql"
	coversPrefix    = "-- covers:"
)

const migrationsDDL = `CREATE TABLE IF NOT EXISTS schema_migrations (
	version    TEXT PRIMARY KEY,
	applied_at INTEGER NOT NULL
)`

func migrate(ctx context.Context, db *sql.DB) error {
	return applyMigrations(ctx, db, sqliteSchema, sqliteSchemaDir)
}

func applyMigrations(ctx context.Context, db *sql.DB, fsys fs.FS, dir string) error {
	return applyMigrationsMode(ctx, db, fsys, dir, true)
}

// applyMigrationsMode lets tests replay every numbered file, bypassing the
// LATEST fast path, to compare the two schemas.
func applyMigrationsMode(ctx context.Context, db *sql.DB, fsys fs.FS, dir string, useLatest bool) error {
	if _, err := db.ExecContext(ctx, migrationsDDL); err != nil {
		return fmt.Errorf("db: create schema_migrations: %w", err)
	}

	names, err := migrationFiles(fsys, dir)
	if err != nil {
		return err
	}
	if useLatest {
		if err := applyLatest(ctx, db, fsys, dir, names); err != nil {
			return err
		}
	}

	for _, name := range names {
		version := strings.TrimSuffix(path.Base(name), ".sql")
		var applied int
		if err := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version,
		).Scan(&applied); err != nil {
			return fmt.Errorf("db: check migration %s: %w", version, err)
		}
		if applied > 0 {
			continue
		}

		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return fmt.Errorf("db: read migration %s: %w", version, err)
		}
		if err := applyOne(ctx, db, version, string(body)); err != nil {
			return err
		}
	}
	return nil
}

func migrationFiles(fsys fs.FS, dir string) ([]string, error) {
	names, err := fs.Glob(fsys, path.Join(dir, "*.sql"))
	if err != nil {
		return nil, fmt.Errorf("db: list migrations: %w", err)
	}
	slices.Sort(names)
	return names, nil
}

// applyLatest is a no-op for an existing database or a tree without
// LATEST.sql. Covers are validated against the files actually present, so a
// renamed migration breaks the build instead of silently re-running DDL.
func applyLatest(ctx context.Context, db *sql.DB, fsys fs.FS, dir string, names []string) error {
	body, err := fs.ReadFile(fsys, path.Join(dir, latestFile))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("db: read latest schema: %w", err)
	}

	var applied int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		return fmt.Errorf("db: check latest schema: %w", err)
	}
	if applied > 0 {
		return nil
	}

	covers, err := parseCovers(string(body))
	if err != nil {
		return err
	}
	known := make(map[string]bool, len(names))
	for _, name := range names {
		known[strings.TrimSuffix(path.Base(name), ".sql")] = true
	}
	for _, version := range covers {
		if !known[version] {
			return fmt.Errorf("db: %s covers unknown migration %q", latestFile, version)
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("db: begin latest schema: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return fmt.Errorf("db: apply latest schema: %w", err)
	}
	now := time.Now().UnixNano()
	for _, version := range covers {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			version, now,
		); err != nil {
			return fmt.Errorf("db: record latest version %s: %w", version, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: commit latest schema: %w", err)
	}
	return nil
}

func parseCovers(body string) ([]string, error) {
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, coversPrefix) {
			continue
		}
		versions := strings.Fields(strings.TrimPrefix(line, coversPrefix))
		if len(versions) == 0 {
			return nil, fmt.Errorf("db: %s has an empty covers list", latestFile)
		}
		return versions, nil
	}
	return nil, fmt.Errorf("db: %s is missing a %q line", latestFile, coversPrefix)
}

func applyOne(ctx context.Context, db *sql.DB, version, body string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("db: begin migration %s: %w", version, err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, body); err != nil {
		return fmt.Errorf("db: apply migration %s: %w", version, err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
		version, time.Now().UnixNano(),
	); err != nil {
		return fmt.Errorf("db: record migration %s: %w", version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: commit migration %s: %w", version, err)
	}
	return nil
}
