package repository_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/repository"
)

func TestSettingRepoCASAndApplyState(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, db.Config{Path: filepath.Join(t.TempDir(), "settings.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	repo := repository.NewSettings(database.DB())

	if _, err := repo.Get(ctx, "setting.system"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Get missing = %v, want ErrNotFound", err)
	}

	first, err := repo.Insert(ctx, "setting.system", `{"site_title":"A"}`, "test", 100)
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if first.Revision != 1 || first.AppliedRevision != 0 {
		t.Fatalf("first = %+v", first)
	}
	if _, err := repo.Insert(ctx, "setting.system", `{}`, "test", 100); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("duplicate Insert = %v, want ErrConflict", err)
	}

	second, err := repo.UpdateCAS(ctx, "setting.system", first.Revision, `{"site_title":"B"}`, "test", 101)
	if err != nil {
		t.Fatalf("UpdateCAS: %v", err)
	}
	if second.Revision != 2 {
		t.Fatalf("revision = %d, want 2", second.Revision)
	}
	if _, err := repo.UpdateCAS(ctx, "setting.system", first.Revision, `{}`, "test", 102); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("stale UpdateCAS = %v, want ErrConflict", err)
	}

	applied, err := repo.MarkApplied(ctx, "setting.system", second.Revision, 103)
	if err != nil || !applied {
		t.Fatalf("MarkApplied = %v, %v", applied, err)
	}
	applied, err = repo.MarkApplied(ctx, "setting.system", first.Revision, 104)
	if err != nil || applied {
		t.Fatalf("stale MarkApplied = %v, %v", applied, err)
	}
	if _, err := repo.MarkApplyError(ctx, "setting.system", first.Revision, "stale"); err != nil {
		t.Fatalf("stale MarkApplyError: %v", err)
	}
	third, err := repo.UpdateCAS(ctx, "setting.system", second.Revision, `{"site_title":"C"}`, "test", 105)
	if err != nil {
		t.Fatalf("third UpdateCAS: %v", err)
	}
	if _, err := repo.MarkApplyError(ctx, "setting.system", third.Revision, "boom"); err != nil {
		t.Fatalf("MarkApplyError: %v", err)
	}
	got, err := repo.Get(ctx, "setting.system")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ApplyError != "boom" || got.AppliedRevision != second.Revision {
		t.Fatalf("row = %+v", got)
	}
}
