package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	echofeat "github.com/lin-snow/ech0/internal/features/echo"
)

func newReaction(user entity.User, echo entity.Echo, typ entity.ReactionType, now time.Time) entity.Reaction {
	return entity.Reaction{
		EchoID:    echo.ID,
		Type:      typ,
		UserID:    &user.ID,
		CreatedAt: now,
	}
}

func TestReactionContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)
	echo := newTestEcho(t, store, user)
	now := time.Now().UTC()

	if err := store.Reactions.Create(ctx, newReaction(user, echo, entity.ReactionHaha, now)); err != nil {
		t.Fatalf("Add: %v", err)
	}
	// Add is idempotent: the second row is ignored, not an error.
	if err := store.Reactions.Create(ctx, newReaction(user, echo, entity.ReactionHaha, now)); err != nil {
		t.Fatalf("Add duplicate: %v", err)
	}
	if err := store.Reactions.Create(ctx, newReaction(user, echo, entity.ReactionWow, now)); err != nil {
		t.Fatalf("Add heart: %v", err)
	}

	viewer := echofeat.Viewer{UserID: &user.ID}
	counts, err := store.Reactions.ListCounts(ctx, []entity.EchoID{echo.ID}, viewer)
	if err != nil {
		t.Fatalf("CountsFor: %v", err)
	}
	byType := map[entity.ReactionType]int{}
	for _, count := range counts[echo.ID] {
		byType[count.Type] = count.Count
		if !count.Reacted {
			t.Fatalf("%s was not marked reacted for its owner", count.Type)
		}
	}
	if byType[entity.ReactionHaha] != 1 || byType[entity.ReactionWow] != 1 {
		t.Fatalf("counts = %+v", byType)
	}

	if err := store.Reactions.Delete(ctx, echo.ID, viewer, entity.ReactionHaha); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	// Remove is idempotent: removing an absent reaction is a no-op.
	if err := store.Reactions.Delete(ctx, echo.ID, viewer, entity.ReactionHaha); err != nil {
		t.Fatalf("repeated Remove = %v", err)
	}
	counts, err = store.Reactions.ListCounts(ctx, []entity.EchoID{echo.ID}, echofeat.Viewer{})
	if err != nil {
		t.Fatalf("CountsFor after remove: %v", err)
	}
	if len(counts[echo.ID]) != 1 || counts[echo.ID][0].Type != entity.ReactionWow {
		t.Fatalf("counts after remove = %+v", counts[echo.ID])
	}
	if counts[echo.ID][0].Reacted {
		t.Fatal("anonymous viewer must not be marked reacted")
	}

	if counts, err := store.Reactions.ListCounts(ctx, nil, echofeat.Viewer{}); err != nil || counts != nil {
		t.Fatalf("CountsFor(nil) = %+v, %v", counts, err)
	}
}
