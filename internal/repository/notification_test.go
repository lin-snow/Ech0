package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/notification"
)

func TestNotificationPreferences(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)
	now := time.Now().UTC()

	preference := entity.NotificationPreference{
		UserID:    user.ID,
		Category:  entity.NotificationCategoryComment,
		Channel:   entity.NotificationChannelEmail,
		Enabled:   false,
		UpdatedAt: now,
	}
	if err := store.Notifications.SetPreference(ctx, preference); err != nil {
		t.Fatalf("SetPreference: %v", err)
	}
	got, ok, err := store.Notifications.GetPreference(ctx, user.ID, preference.Category, preference.Channel)
	if err != nil || !ok {
		t.Fatalf("GetPreference = %+v, %v, %v", got, ok, err)
	}
	if got.Enabled {
		t.Fatalf("preference = %+v", got)
	}

	// Upsert replaces the row instead of duplicating it.
	preference.Enabled = true
	preference.UpdatedAt = now.Add(time.Minute)
	if err := store.Notifications.SetPreference(ctx, preference); err != nil {
		t.Fatalf("SetPreference upsert: %v", err)
	}
	list, err := store.Notifications.ListPreferences(ctx, user.ID)
	if err != nil || len(list) != 1 || !list[0].Enabled {
		t.Fatalf("ListPreferences = %+v, %v", list, err)
	}

	if err := store.Notifications.DeletePreference(ctx, user.ID, preference.Category, preference.Channel); err != nil {
		t.Fatalf("DeletePreference: %v", err)
	}
	if _, ok, err := store.Notifications.GetPreference(ctx, user.ID, preference.Category, preference.Channel); err != nil || ok {
		t.Fatalf("preference survived delete: %v, %v", ok, err)
	}
}

func TestNotificationContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)
	other := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), time.Now().UTC()),
		Username: "other",
		Role:     entity.UserRoleAdmin,
		Status:   entity.UserStatusActive,
	}
	if err := store.Users.Create(ctx, other); err != nil {
		t.Fatalf("create other user: %v", err)
	}
	now := time.Now().UTC()

	fact := entity.Notification{
		Base:           entity.Base[entity.NotificationID]{ID: entity.NewNotificationID(), CreatedAt: now},
		Kind:           "comment.created",
		Category:       entity.NotificationCategoryComment,
		SubjectType:    "comment",
		SubjectID:      "comment-1",
		Payload:        json.RawMessage(`{"commentId":"comment-1","echoId":"echo-1","authorName":"Guest","content":"hi"}`),
		PayloadVersion: entity.NotificationPayloadVersion,
	}
	delivery := entity.NotificationDelivery{
		NotificationID: fact.ID,
		UserID:         user.ID,
		Channel:        entity.NotificationChannelEmail,
		Status:         entity.NotificationDeliveryPending,
		NextAttemptAt:  now,
	}
	if err := store.Notifications.Create(ctx, fact, []entity.NotificationRecipient{{
		NotificationID: fact.ID,
		UserID:         user.ID,
		CreatedAt:      now,
	}}, []entity.NotificationDelivery{delivery}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := store.Notifications.Get(ctx, fact.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Kind != fact.Kind || string(got.Payload) != string(fact.Payload) {
		t.Fatalf("notification = %+v", got)
	}

	// The recipient sees the row; a different user does not.
	items, next, err := store.Notifications.ListForUser(ctx, user.ID, notification.ListQuery{Limit: 10})
	if err != nil {
		t.Fatalf("ListForUser: %v", err)
	}
	if len(items) != 1 || next != nil || items[0].ReadAt != nil {
		t.Fatalf("items = %+v next = %v", items, next)
	}
	if items, _, err := store.Notifications.ListForUser(ctx, other.ID, notification.ListQuery{Limit: 10}); err != nil || len(items) != 0 {
		t.Fatalf("other inbox = %+v, %v", items, err)
	}
	if _, err := store.Notifications.GetForUser(ctx, other.ID, fact.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("GetForUser other = %v, want ErrNotFound", err)
	}

	if count, err := store.Notifications.UnreadCount(ctx, user.ID); err != nil || count != 1 {
		t.Fatalf("UnreadCount = %d, %v", count, err)
	}

	// Marking read is idempotent and scoped to the caller.
	if err := store.Notifications.MarkRead(ctx, user.ID, fact.ID, now.Add(time.Minute)); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	if err := store.Notifications.MarkRead(ctx, user.ID, fact.ID, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("repeated MarkRead: %v", err)
	}
	item, err := store.Notifications.GetForUser(ctx, user.ID, fact.ID)
	if err != nil {
		t.Fatalf("GetForUser: %v", err)
	}
	if item.ReadAt == nil {
		t.Fatal("read_at was not set")
	}
	if err := store.Notifications.MarkRead(ctx, other.ID, fact.ID, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("MarkRead other = %v, want ErrNotFound", err)
	}

	// A second unread row is cleared by MarkAllRead.
	second := fact
	second.ID = entity.NewNotificationID()
	second.CreatedAt = now.Add(time.Second)
	if err := store.Notifications.Create(ctx, second, []entity.NotificationRecipient{{
		NotificationID: second.ID,
		UserID:         user.ID,
		CreatedAt:      second.CreatedAt,
	}}, nil); err != nil {
		t.Fatalf("Create second: %v", err)
	}
	if updated, err := store.Notifications.MarkAllRead(ctx, user.ID, now); err != nil || updated != 1 {
		t.Fatalf("MarkAllRead = %d, %v", updated, err)
	}

	// Keyset paging walks both rows newest first.
	page, next, err := store.Notifications.ListForUser(ctx, user.ID, notification.ListQuery{Limit: 1})
	if err != nil {
		t.Fatalf("ListForUser page 1: %v", err)
	}
	if len(page) != 1 || next == nil || page[0].Notification.ID != second.ID {
		t.Fatalf("page 1 = %+v next = %v", page, next)
	}
	page, next, err = store.Notifications.ListForUser(ctx, user.ID, notification.ListQuery{After: next, Limit: 1})
	if err != nil {
		t.Fatalf("ListForUser page 2: %v", err)
	}
	if len(page) != 1 || next != nil || page[0].Notification.ID != fact.ID {
		t.Fatalf("page 2 = %+v next = %v", page, next)
	}

	// Delivery claiming is exclusive, and reset recovers a crashed sender.
	due, err := store.Notifications.ListDueDeliveries(ctx, now, 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("ListDueDeliveries = %+v, %v", due, err)
	}
	claimed, err := store.Notifications.ClaimDelivery(ctx, due[0])
	if err != nil || !claimed {
		t.Fatalf("ClaimDelivery = %v, %v", claimed, err)
	}
	claimed, err = store.Notifications.ClaimDelivery(ctx, due[0])
	if err != nil || claimed {
		t.Fatalf("second ClaimDelivery = %v, %v", claimed, err)
	}
	if err := store.Notifications.ResetSendingDeliveries(ctx); err != nil {
		t.Fatalf("ResetSendingDeliveries: %v", err)
	}
	sent := time.Now().UTC()
	due[0].Status = entity.NotificationDeliverySent
	due[0].Attempts = 1
	due[0].SentAt = &sent
	if err := store.Notifications.SetDeliveryStatus(ctx, due[0]); err != nil {
		t.Fatalf("SetDeliveryStatus: %v", err)
	}
	if due, err := store.Notifications.ListDueDeliveries(ctx, now.Add(time.Hour), 10); err != nil || len(due) != 0 {
		t.Fatalf("sent delivery still due: %+v, %v", due, err)
	}

	// Pruning the fact cascades to recipient and delivery rows.
	if err := store.Notifications.DeleteBefore(ctx, now.Add(time.Hour)); err != nil {
		t.Fatalf("DeleteBefore: %v", err)
	}
	if _, err := store.Notifications.Get(ctx, fact.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Get after prune = %v, want ErrNotFound", err)
	}
	if count, err := store.Notifications.UnreadCount(ctx, user.ID); err != nil || count != 0 {
		t.Fatalf("UnreadCount after prune = %d, %v", count, err)
	}
}
