package db

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGeneratedTypesStayInRepository keeps sqlcgen out of services, handlers,
// and any other package: transport never sees database rows.
func TestGeneratedTypesStayInRepository(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve module root: %v", err)
	}
	const needle = `"github.com/lin-snow/ech0/internal/db/sqlcgen"`
	skip := map[string]bool{
		".git": true, "node_modules": true, "web": true,
		filepath.Join(root, "internal", "repository"):             true,
		filepath.Join(root, "internal", "db", "sqlcgen"):          true,
		filepath.Join(root, "internal", "db", "boundary_test.go"): true,
	}
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if skip[path] {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), needle) {
			rel, _ := filepath.Rel(root, path)
			t.Errorf("%s imports sqlcgen; only internal/repository may see generated rows", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk module: %v", err)
	}
}
