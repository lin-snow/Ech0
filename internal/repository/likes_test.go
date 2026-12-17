package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/pkg/common/collection"
)

func TestLikeContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	author := newTestUser(t, store)
	reader := newTestUser(t, store)
	pub := newTestEcho(t, store, author)
	now := time.Now().UTC()

	member := echo.Viewer{UserID: &reader.ID}
	visitor := echo.Viewer{VisitorKey: "visitor-key"}
	otherVisitor := echo.Viewer{VisitorKey: "other-visitor-key"}

	// A new member like reports true; a repeat is idempotent and reports false.
	if created, err := store.Likes.Create(ctx, entity.Like{
		EchoID: pub.ID, UserID: &reader.ID, CreatedAt: now,
	}); err != nil || !created {
		t.Fatalf("create member like = %v, %v", created, err)
	}
	if created, err := store.Likes.Create(ctx, entity.Like{
		EchoID: pub.ID, UserID: &reader.ID, CreatedAt: now,
	}); err != nil || created {
		t.Fatalf("repeat member like = %v, %v", created, err)
	}
	if _, err := store.Likes.Create(ctx, entity.Like{
		EchoID: pub.ID, VisitorKey: "visitor-key", CreatedAt: now,
	}); err != nil {
		t.Fatalf("create visitor like: %v", err)
	}

	// The total includes Visitors, and "liked" is relative to the viewer.
	counts, err := store.Likes.ListCounts(ctx, []entity.EchoID{pub.ID}, member)
	if err != nil {
		t.Fatalf("counts for member: %v", err)
	}
	if got := counts[pub.ID]; got.Count != 2 || !got.Liked {
		t.Fatalf("member counts = %+v", got)
	}
	counts, err = store.Likes.ListCounts(ctx, []entity.EchoID{pub.ID}, visitor)
	if err != nil {
		t.Fatalf("counts for visitor: %v", err)
	}
	if got := counts[pub.ID]; got.Count != 2 || !got.Liked {
		t.Fatalf("visitor counts = %+v", got)
	}
	counts, err = store.Likes.ListCounts(ctx, []entity.EchoID{pub.ID}, otherVisitor)
	if err != nil {
		t.Fatalf("counts for other visitor: %v", err)
	}
	if got := counts[pub.ID]; got.Count != 2 || got.Liked {
		t.Fatalf("other visitor counts = %+v", got)
	}

	// Visitors are counted but never listed as actors.
	page, visitors, err := store.Likes.ListActors(ctx, pub.ID, nil, 10)
	if err != nil {
		t.Fatalf("actors: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].UserID != reader.ID || visitors != 1 {
		t.Fatalf("actors = %+v, visitors = %d", page.Items, visitors)
	}

	// A member delete leaves the Visitor row untouched.
	if err := store.Likes.Delete(ctx, pub.ID, member); err != nil {
		t.Fatalf("delete member like: %v", err)
	}
	if err := store.Likes.Delete(ctx, pub.ID, member); err != nil {
		t.Fatalf("repeat delete = %v", err)
	}
	counts, err = store.Likes.ListCounts(ctx, []entity.EchoID{pub.ID}, member)
	if err != nil {
		t.Fatalf("counts after delete: %v", err)
	}
	if got := counts[pub.ID]; got.Count != 1 || got.Liked {
		t.Fatalf("counts after delete = %+v", got)
	}
}

func TestLikeActorsPage(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	author := newTestUser(t, store)
	pub := newTestEcho(t, store, author)
	now := time.Now().UTC()

	users := make([]entity.User, 0, 3)
	for range 3 {
		users = append(users, newTestUser(t, store))
	}
	for i, user := range users {
		if _, err := store.Likes.Create(ctx, entity.Like{
			EchoID: pub.ID, UserID: &user.ID, CreatedAt: now.Add(time.Duration(i) * time.Second),
		}); err != nil {
			t.Fatalf("create like %d: %v", i, err)
		}
	}

	first, visitors, err := store.Likes.ListActors(ctx, pub.ID, nil, 2)
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if len(first.Items) != 2 || first.Next == nil || visitors != 0 {
		t.Fatalf("first page = %+v, visitors = %d", first.Items, visitors)
	}
	last := users[len(users)-1]
	if first.Items[0].UserID != last.ID {
		t.Fatalf("first actor = %s, want newest %s", first.Items[0].UserID, last.ID)
	}

	second, _, err := store.Likes.ListActors(ctx, pub.ID, first.Next, 2)
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if len(second.Items) != 1 || second.Next != nil {
		t.Fatalf("second page = %+v", second.Items)
	}
	seen := collection.Unique([]entity.UserID{first.Items[0].UserID, first.Items[1].UserID, second.Items[0].UserID})
	if len(seen) != 3 {
		t.Fatalf("pages repeated an actor: %+v", seen)
	}
}
