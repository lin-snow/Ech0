package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

func TestSettingRepoCASAndApplyState(t *testing.T) {
	ctx := context.Background()
	repo := newTestStore(t).Settings

	if _, err := repo.Get(ctx, "setting.system"); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Get missing = %v, want entity.ErrNotFound", err)
	}

	first, err := repo.Create(ctx, "setting.system", `{"siteTitle":"A"}`, "test", time.Unix(100, 0))
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if first.Revision != 1 || first.AppliedRevision != 0 {
		t.Fatalf("first = %+v", first)
	}
	if _, err := repo.Create(ctx, "setting.system", `{}`, "test", time.Unix(100, 0)); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("duplicate Insert = %v, want entity.ErrDuplicate", err)
	}

	second, err := repo.UpdateCAS(ctx, "setting.system", first.Revision, `{"siteTitle":"B"}`, "test", time.Unix(101, 0))
	if err != nil {
		t.Fatalf("UpdateCAS: %v", err)
	}
	if second.Revision != 2 {
		t.Fatalf("revision = %d, want 2", second.Revision)
	}
	if _, err := repo.UpdateCAS(ctx, "setting.system", first.Revision, `{}`, "test", time.Unix(102, 0)); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("stale UpdateCAS = %v, want entity.ErrConflict", err)
	}

	applied, err := repo.SetApplied(ctx, "setting.system", second.Revision, time.Unix(103, 0))
	if err != nil || !applied {
		t.Fatalf("MarkApplied = %v, %v", applied, err)
	}
	applied, err = repo.SetApplied(ctx, "setting.system", first.Revision, time.Unix(104, 0))
	if err != nil || applied {
		t.Fatalf("stale MarkApplied = %v, %v", applied, err)
	}
	if _, err := repo.SetApplyError(ctx, "setting.system", first.Revision, "stale"); err != nil {
		t.Fatalf("stale MarkApplyError: %v", err)
	}
	third, err := repo.UpdateCAS(ctx, "setting.system", second.Revision, `{"siteTitle":"C"}`, "test", time.Unix(105, 0))
	if err != nil {
		t.Fatalf("third UpdateCAS: %v", err)
	}
	if _, err := repo.SetApplyError(ctx, "setting.system", third.Revision, "boom"); err != nil {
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
