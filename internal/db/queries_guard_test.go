package db

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestQueriesUseNamedParameters rejects positional placeholders. Named
// parameters are what keep call sites readable and survive column reordering.
func TestQueriesUseNamedParameters(t *testing.T) {
	entries, err := os.ReadDir("queries")
	if err != nil {
		t.Fatalf("read queries dir: %v", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		data, err := os.ReadFile(filepath.Join("queries", entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		text := string(data)
		if strings.Contains(text, "?") {
			t.Errorf("%s uses a positional placeholder; use sqlc.arg/sqlc.narg", entry.Name())
		}
		if !strings.Contains(text, "sqlc.") {
			t.Errorf("%s declares no named parameters", entry.Name())
		}
	}
}
