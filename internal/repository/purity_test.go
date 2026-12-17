package repository

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoRawSQL keeps every statement in internal/db/queries. The only place a
// transaction may start is the Store kernel; everything else goes through it.
func TestNoRawSQL(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read repository dir: %v", err)
	}
	forbidden := []string{".ExecContext(", ".QueryContext(", ".QueryRowContext(", "BeginTx("}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if name == "store.go" {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		text := string(data)
		for _, needle := range forbidden {
			if strings.Contains(text, needle) {
				t.Errorf("%s contains raw SQL or a direct transaction (%s); move it to internal/db/queries", name, needle)
			}
		}
	}
}

// TestNoAuthMechanismsImports keeps authorization vocabulary out of this layer.
// Repositories take plain entity values; the service resolves the caller's
// authority before calling them.
func TestNoAuthMechanismsImports(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read repository dir: %v", err)
	}
	const authPkg = "github.com/lin-snow/ech0/internal/auth/"
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if strings.Contains(string(data), authPkg) {
			t.Errorf("%s imports %s; pass plain entity values instead", name, authPkg)
		}
	}
}

// TestOwnerColumnsHaveOneWriter keeps files.owner_* on a single write path.
// Files, Echoes, and Users call the helpers in file_ownership.go; any direct
// claim call elsewhere would let ownership rules diverge again.
func TestOwnerColumnsHaveOneWriter(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read repository dir: %v", err)
	}
	forbidden := []string{
		".ClaimEchoOwner(", ".ReleaseEchoOwner(",
		".ClaimPublicOwner(", ".AssignAvatarOwner(", ".ReleaseAvatarOwner(",
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if name == "file_ownership.go" {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		text := string(data)
		for _, needle := range forbidden {
			if strings.Contains(text, needle) {
				t.Errorf("%s writes owner columns directly (%s); use internal/repository/file_ownership.go", name, needle)
			}
		}
	}
}
