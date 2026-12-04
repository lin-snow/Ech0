package db

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// TestLatestMatchesReplay is the drift alarm: a brand-new database built from
// LATEST.sql and one built by replaying every numbered file must end up with
// byte-identical DDL. Without it, a forgotten covers entry or an edited
// LATEST.sql only shows up on a user's first install.
func TestLatestMatchesReplay(t *testing.T) {
	ctx := context.Background()

	fresh := openRaw(t, filepath.Join(t.TempDir(), "fresh.db"))
	if err := migrate(ctx, fresh); err != nil {
		t.Fatalf("fresh install: %v", err)
	}

	replayed := openRaw(t, filepath.Join(t.TempDir(), "replayed.db"))
	if err := applyMigrationsMode(ctx, replayed, sqliteSchema, sqliteSchemaDir, false); err != nil {
		t.Fatalf("replay: %v", err)
	}

	got, want := schemaDump(t, fresh), schemaDump(t, replayed)
	if got != want {
		t.Fatalf("LATEST.sql drifted from the numbered migrations\nlatest:\n%s\nreplay:\n%s", got, want)
	}

	var versions int
	if err := fresh.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&versions); err != nil {
		t.Fatalf("schema_migrations: %v", err)
	}
	if versions != 11 {
		t.Fatalf("fresh install stamped %d versions, want 11", versions)
	}
}

func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetMaxOpenConns(1)
	return conn
}

func schemaDump(t *testing.T, conn *sql.DB) string {
	t.Helper()
	rows, err := conn.QueryContext(context.Background(), `SELECT type, name, coalesce(sql, '') FROM sqlite_master
		WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name`)
	if err != nil {
		t.Fatalf("sqlite_master: %v", err)
	}
	defer func() { _ = rows.Close() }()

	var b strings.Builder
	for rows.Next() {
		var kind, name, ddl string
		if err := rows.Scan(&kind, &name, &ddl); err != nil {
			t.Fatalf("scan: %v", err)
		}
		fmt.Fprintf(&b, "%s %s: %s\n", kind, name, strings.Join(strings.Fields(ddl), " "))
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("sqlite_master rows: %v", err)
	}
	return b.String()
}
