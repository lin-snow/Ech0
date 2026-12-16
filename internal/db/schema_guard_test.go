package db

import (
	"os"
	"strings"
	"testing"
)

// TestSchemaIsOneStrictMigration guards the shape of the single init file:
// SQLite cannot alter tables, so every later change starts here; STRICT is
// what makes type mistakes fail at write time.
func TestSchemaIsOneStrictMigration(t *testing.T) {
	entries, err := os.ReadDir("migrations/sqlite")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	// Only .sql files are migrations; schema.mmd documents this one and is ignored.
	var sqlFiles []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			sqlFiles = append(sqlFiles, e.Name())
		}
	}
	if len(sqlFiles) != 1 || sqlFiles[0] != "0001_init.sql" {
		t.Fatalf("want exactly 0001_init.sql, got %v", sqlFiles)
	}
	data, err := os.ReadFile("migrations/sqlite/0001_init.sql")
	if err != nil {
		t.Fatalf("read init migration: %v", err)
	}
	sql := string(data)
	if got, want := strings.Count(sql, "CREATE TABLE"), strings.Count(sql, ") STRICT;"); got != want {
		t.Fatalf("%d CREATE TABLE but %d tables end with ) STRICT;", got, want)
	}
	if !strings.Contains(sql, "CREATE TABLE app_kv") {
		t.Fatal("app_kv table is missing; it is reserved for internal state")
	}
	if strings.Contains(sql, "file_owners") {
		t.Fatal("file_owners must stay merged into files")
	}
}
