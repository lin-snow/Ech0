package db_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/lin-snow/ech0/internal/db"
)

func TestOpenMigratesOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()

	first, err := db.Open(ctx, db.Config{Path: path})
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	var applied int
	if err := first.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatalf("schema_migrations: %v", err)
	}
	if applied != 11 {
		t.Fatalf("applied migrations = %d, want 11", applied)
	}

	var table string
	if err := first.DB().QueryRowContext(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'files'`,
	).Scan(&table); err != nil {
		t.Fatalf("files table: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	second, err := db.Open(ctx, db.Config{Path: path})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = second.Close() }()
	if err := second.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatalf("schema_migrations after reopen: %v", err)
	}
	if applied != 11 {
		t.Fatalf("replayed migrations: %d rows, want 11", applied)
	}
}

// TestPragmasApplied guards the DSN: WAL, the busy timeout, immediate
// transactions, and foreign keys must all be live on every connection, since
// each one is what keeps SQLite from surfacing as SQLITE_BUSY under load.
func TestPragmasApplied(t *testing.T) {
	ctx := context.Background()
	handle, err := db.Open(ctx, db.Config{Path: filepath.Join(t.TempDir(), "pragma.db")})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = handle.Close() }()

	var journalMode string
	if err := handle.DB().QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	var busyTimeout int
	if err := handle.DB().QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatalf("busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Fatalf("busy_timeout = %d, want 5000", busyTimeout)
	}

	var synchronous int
	if err := handle.DB().QueryRowContext(ctx, `PRAGMA synchronous`).Scan(&synchronous); err != nil {
		t.Fatalf("synchronous: %v", err)
	}
	if synchronous != 1 {
		t.Fatalf("synchronous = %d, want 1 (NORMAL)", synchronous)
	}

	var foreignKeys int
	if err := handle.DB().QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}
}

func TestOpenRequiresPath(t *testing.T) {
	if _, err := db.Open(context.Background(), db.Config{}); err == nil {
		t.Fatal("Open without a path succeeded, want error")
	}
}

// TestOpenRejectsUnwritableDir covers the container failure mode the probe
// exists for: WAL needs the directory, not just the file.
func TestOpenRejectsUnwritableDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	if _, err := db.Open(context.Background(), db.Config{Path: filepath.Join(dir, "x.db")}); err == nil {
		t.Fatal("open succeeded in a read-only directory")
	}
}
