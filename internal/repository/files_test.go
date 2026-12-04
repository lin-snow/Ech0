package repository_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
)

func newRepo(t *testing.T) *repository.Files {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "repo.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return repository.NewFiles(database.DB())
}

func newFile(t *testing.T, key string) entity.File {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	return entity.File{
		Mutable: entity.Mutable[entity.FileID]{
			Base:      entity.Base[entity.FileID]{ID: entity.FileID(uuid.NewV7()), CreatedAt: now},
			UpdatedAt: now,
			Version:   1,
		},
		Kind:       entity.FileKindManaged,
		Name:       "a.txt",
		MIMEType:   "text/plain",
		Size:       3,
		StorageID:  "local",
		StorageKey: key,
	}
}

func TestFileLifecycle(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	file := newFile(t, "local/ab/cd/1.bin")

	if err := repo.Insert(ctx, file); err != nil {
		t.Fatalf("insert: %v", err)
	}
	got, err := repo.Get(ctx, file.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status() != entity.StatusActive {
		t.Fatalf("status = %q, want active", got.Status())
	}

	renamed, err := repo.Rename(ctx, file.ID, "b.png", now)
	if err != nil || renamed.Name != "b.png" || renamed.Version != 2 {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}

	if _, err := repo.Tombstone(ctx, file.ID, now, now); err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	items, err := repo.ClaimPurge(ctx, now.Add(time.Second), now.Add(time.Hour), 10)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if len(items) != 1 || items[0].StorageKey != "local/ab/cd/1.bin" {
		t.Fatalf("claim = %+v", items)
	}
	if len(items[0].StorageID) == 0 {
		t.Fatal("claim lost the mount id")
	}

	// A stale lease must not delete the row.
	if err := repo.Purge(ctx, file.ID, now.Add(2*time.Hour)); err != nil {
		t.Fatalf("purge with wrong lease: %v", err)
	}
	if _, err := repo.Get(ctx, file.ID); err != nil {
		t.Fatalf("row vanished before its lease: %v", err)
	}

	if err := repo.Purge(ctx, file.ID, now.Add(time.Hour)); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if _, err := repo.Get(ctx, file.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("get after purge = %v, want ErrNotFound", err)
	}
}

func TestLiveKeyIsUnique(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	first := newFile(t, "local/same")
	if err := repo.Insert(ctx, first); err != nil {
		t.Fatalf("first insert: %v", err)
	}

	second := newFile(t, "local/same")
	if err := repo.Insert(ctx, second); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("duplicate insert = %v, want ErrConflict", err)
	}
}
