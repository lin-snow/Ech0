package notification

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	"github.com/lin-snow/ech0/internal/setting"
)

// cancelAwareUsers reproduces the repository adapter: a canceled context is an
// error, not something a store ignores.
type cancelAwareUsers struct{ *fakeUsers }

func (u cancelAwareUsers) Get(ctx context.Context, id entity.UserID) (entity.User, error) {
	if err := ctx.Err(); err != nil {
		return entity.User{}, err
	}
	return u.fakeUsers.Get(ctx, id)
}

// The bus hands an async event to the dispatcher after the HTTP request that
// published it has returned, so the request context is already canceled. A
// canceled context must not cost the event its local delivery.
func TestEchoLikedDeliversAfterRequestCancellation(t *testing.T) {
	settingsStore := setting.NewStore()
	settingsStore.Publish(setting.Entry{
		Key: setting.KeyNotification, Revision: 1,
		Value: setting.Notification{InAppEnabled: true},
	})
	users := newFakeUsers()
	author := newTestUser(t, "owner", "owner@example.com")
	actor := newTestUser(t, "mia", "mia@example.com")
	users.add(author, actor)
	store := newFakeStore()
	svc := newTestService(t, store, settingsStore, users, &fakeChannel{name: entity.NotificationChannelEmail})
	dispatcher := NewDispatcher(svc, cancelAwareUsers{users})

	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), author.ID, time.Now().UTC())
	echo.Content = "A walk by the river"

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // as the bus sees it once the request is over

	if err := dispatcher.onEchoLiked(ctx, event.EchoLiked{Echo: echo, ActorID: actor.ID}); err != nil {
		t.Fatalf("onEchoLiked: %v", err)
	}
	if len(store.notifications) != 1 {
		t.Fatalf("stored %d notifications, want 1", len(store.notifications))
	}
	for id := range store.notifications {
		if _, ok := store.recipients[id][author.ID]; !ok {
			t.Fatal("the echo author has no inbox row")
		}
	}
}
