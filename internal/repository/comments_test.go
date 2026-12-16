package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

func TestCommentContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)
	echo := newTestEcho(t, store, user)
	now := time.Now().UTC()

	comment := entity.NewComment(entity.NewCommentID(), echo.ID, now)
	comment.Content = "hello"
	comment.AuthorName = "Guest"
	comment.AuthorEmail = "guest@example.com"
	if err := store.Comments.Create(ctx, comment); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := store.Comments.Get(ctx, comment.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Content != "hello" || got.Status != entity.CommentStatusPending || got.Version != 1 {
		t.Fatalf("comment = %+v", got)
	}

	expected := uint64(1)
	updated, err := store.Comments.SetStatus(ctx, comment.ID, entity.CommentStatusApproved, &expected, now.Add(time.Second))
	if err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if updated.Status != entity.CommentStatusApproved || updated.Version != 2 {
		t.Fatalf("updated = %+v", updated)
	}

	// A stale version is a conflict, not a not-found.
	if _, err := store.Comments.SetStatus(ctx, comment.ID, entity.CommentStatusRejected, &expected, now.Add(2*time.Second)); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("stale SetStatus = %v, want entity.ErrConflict", err)
	}
	// An absent row is a not-found.
	if _, err := store.Comments.SetStatus(ctx, entity.CommentID(uuid.NewV7()), entity.CommentStatusApproved, nil, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("SetStatus missing = %v, want entity.ErrNotFound", err)
	}

	if err := store.Comments.SoftDelete(ctx, comment.ID, now.Add(3*time.Second)); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	got, err = store.Comments.Get(ctx, comment.ID)
	if err != nil {
		t.Fatalf("Get after delete: %v", err)
	}
	if !got.Deleted() {
		t.Fatal("comment was not soft-deleted")
	}
	// Repeating the delete is a not-found, matching Echo delete semantics.
	if err := store.Comments.SoftDelete(ctx, comment.ID, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("repeated SoftDelete = %v, want entity.ErrNotFound", err)
	}
}
