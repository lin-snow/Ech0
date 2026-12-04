package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure-Go driver, no cgo
)

// Config locates the database. DSN wins when set; otherwise Path is required
// and turned into a SQLite URI with the pragmas this process needs.
type Config struct {
	Path string // SQLite file; the process decides where it lives
	DSN  string // full driver DSN; overrides Path
}

// DB owns the pool. Providers and the repository borrow SQL(); only this type
// closes it, and it must be the last closer in the process.
type DB struct {
	sql *sql.DB
}

func Open(ctx context.Context, cfg Config) (*DB, error) {
	dsn := cfg.DSN
	if dsn == "" {
		if cfg.Path == "" {
			return nil, errors.New("db: path required")
		}
		path := cfg.Path
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("db: %w", err)
		}
		if err := ensureWritable(dir); err != nil {
			return nil, err
		}
		// WAL lets readers proceed while a writer holds the lock; immediate
		// transactions take the write lock at BEGIN, so a read-then-write
		// transaction never fails upgrading mid-flight (SQLITE_BUSY_SNAPSHOT),
		// and busy_timeout applies while waiting for the lock instead.
		dsn = "file:" + path +
			"?_pragma=journal_mode(WAL)" +
			"&_pragma=busy_timeout(5000)" +
			"&_pragma=foreign_keys(1)" +
			"&_pragma=synchronous(NORMAL)" +
			"&_txlock=immediate"
	}

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("db: %w", err)
	}
	// One writer by construction: SQLite has a single write lock, and a pool
	// would only turn contention into SQLITE_BUSY retries.
	sqlDB.SetMaxOpenConns(1)

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("db: %w", err)
	}
	if err := migrate(ctx, sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return &DB{sql: sqlDB}, nil
}

// ensureWritable probes the directory the database lives in. SQLite creates
// -wal/-shm beside the file, so a root-owned data directory from an older
// container image fails here with a clear message instead of surfacing as an
// opaque "unable to open database file" from the driver.
func ensureWritable(dir string) error {
	probe, err := os.CreateTemp(dir, ".ech0-write-probe-*")
	if err != nil {
		return fmt.Errorf("db: data directory %s is not writable (%w); WAL/SHM files are created beside the database", dir, err)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

// DB is the handle providers and the repository build on, named after what
// it returns. Callers never close it.
func (d *DB) DB() *sql.DB { return d.sql }

func (d *DB) Close() error { return d.sql.Close() }
