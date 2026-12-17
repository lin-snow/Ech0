package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

func TestTagContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC()

	tag := entity.Tag{
		Mutable: entity.NewMutable(entity.TagID(uuid.NewV7()), now),
		Name:    "Go",
		Slug:    entity.TagSlug("Go"),
	}
	if err := store.Tags.Create(ctx, tag); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := store.Tags.Get(ctx, tag.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Go" || got.Slug != "go" || got.Version != 1 {
		t.Fatalf("tag = %+v", got)
	}

	byName, err := store.Tags.GetByName(ctx, "gO")
	if err != nil {
		t.Fatalf("GetByName: %v", err)
	}
	if byName.ID != tag.ID {
		t.Fatalf("GetByName id = %v, want %v", byName.ID, tag.ID)
	}

	if _, err := store.Tags.Get(ctx, entity.TagID(uuid.NewV7())); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Get missing = %v, want entity.ErrNotFound", err)
	}
	if _, err := store.Tags.GetByName(ctx, "missing"); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("GetByName missing = %v, want entity.ErrNotFound", err)
	}

	// The slug index and the lower(name) index are both uniqueness rules.
	duplicateSlug := entity.Tag{
		Mutable: entity.NewMutable(entity.TagID(uuid.NewV7()), now),
		Name:    "Golang",
		Slug:    "go",
	}
	if err := store.Tags.Create(ctx, duplicateSlug); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("duplicate slug = %v, want entity.ErrDuplicate", err)
	}
	duplicateName := entity.Tag{
		Mutable: entity.NewMutable(entity.TagID(uuid.NewV7()), now),
		Name:    "GO",
		Slug:    "go-2",
	}
	if err := store.Tags.Create(ctx, duplicateName); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("duplicate name = %v, want entity.ErrDuplicate", err)
	}

	if many, err := store.Tags.GetByIDs(ctx, nil); err != nil || many != nil {
		t.Fatalf("GetMany(nil) = %v, %v", many, err)
	}
	many, err := store.Tags.GetByIDs(ctx, []entity.TagID{tag.ID})
	if err != nil || len(many) != 1 {
		t.Fatalf("GetMany = %+v, %v", many, err)
	}

	if err := store.Tags.Delete(ctx, tag.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := store.Tags.Delete(ctx, tag.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("repeated Delete = %v, want entity.ErrNotFound", err)
	}
}
