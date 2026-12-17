package notification

import (
	"context"
	"errors"
	"testing"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
)

func TestPreferenceCacheAvoidsRepeatedReads(t *testing.T) {
	users := newFakeUsers()
	user := newTestUser(t, "admin", "admin@example.com")
	users.add(user)
	store := newFakeStore()
	svc := newTestService(t, store, setting.NewStore(), users, &fakeChannel{name: entity.NotificationChannelEmail})
	ctx := context.Background()

	allowed, err := svc.userAllows(ctx, user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail)
	if err != nil || !allowed {
		t.Fatalf("first userAllows = %v, %v", allowed, err)
	}
	if store.getPreferenceCalls != 1 {
		t.Fatalf("GetPreference calls = %d, want 1", store.getPreferenceCalls)
	}

	allowed, err = svc.userAllows(ctx, user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail)
	if err != nil || !allowed {
		t.Fatalf("cached userAllows = %v, %v", allowed, err)
	}
	if store.getPreferenceCalls != 1 {
		t.Fatalf("cached read reached the store: %d calls", store.getPreferenceCalls)
	}

	disabled := false
	if _, err := svc.SetPreference(ctx, user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail, &disabled); err != nil {
		t.Fatalf("SetPreference: %v", err)
	}
	allowed, err = svc.userAllows(ctx, user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail)
	if err != nil || allowed {
		t.Fatalf("after disable = %v, %v", allowed, err)
	}
	calls := store.getPreferenceCalls
	if _, err := svc.userAllows(ctx, user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail); err != nil {
		t.Fatalf("cached disabled userAllows: %v", err)
	}
	if store.getPreferenceCalls != calls {
		t.Fatalf("disabled value was not cached: %d calls, want %d", store.getPreferenceCalls, calls)
	}

	if _, err := svc.SetPreference(ctx, user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail, nil); err != nil {
		t.Fatalf("clear preference: %v", err)
	}
	allowed, err = svc.userAllows(ctx, user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail)
	if err != nil || !allowed {
		t.Fatalf("after clear = %v, %v", allowed, err)
	}
}

func TestPreferenceCacheDoesNotCacheErrors(t *testing.T) {
	users := newFakeUsers()
	user := newTestUser(t, "admin", "admin@example.com")
	users.add(user)
	store := newFakeStore()
	svc := newTestService(t, store, setting.NewStore(), users, &fakeChannel{name: entity.NotificationChannelEmail})
	ctx := context.Background()

	store.preferenceErr = errors.New("database is down")
	if _, err := svc.userAllows(ctx, user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail); err == nil {
		t.Fatal("userAllows swallowed the store error")
	}

	store.preferenceErr = nil
	if err := store.SetPreference(ctx, entity.NotificationPreference{
		UserID:   user.ID,
		Category: entity.NotificationCategoryComment,
		Channel:  entity.NotificationChannelEmail,
		Enabled:  false,
	}); err != nil {
		t.Fatalf("SetPreference: %v", err)
	}
	allowed, err := svc.userAllows(ctx, user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail)
	if err != nil || allowed {
		t.Fatalf("retry = %v, %v; want false, nil", allowed, err)
	}
	if store.getPreferenceCalls != 2 {
		t.Fatalf("GetPreference calls = %d, want 2", store.getPreferenceCalls)
	}
}

func TestUserAllowsSecuritySkipsCache(t *testing.T) {
	users := newFakeUsers()
	user := newTestUser(t, "admin", "admin@example.com")
	users.add(user)
	store := newFakeStore()
	svc := newTestService(t, store, setting.NewStore(), users, &fakeChannel{name: entity.NotificationChannelEmail})

	allowed, err := svc.userAllows(context.Background(), user.ID,
		entity.NotificationCategorySecurity, entity.NotificationChannelEmail)
	if err != nil || !allowed {
		t.Fatalf("security userAllows = %v, %v", allowed, err)
	}
	if store.getPreferenceCalls != 0 {
		t.Fatalf("security check read a preference: %d calls", store.getPreferenceCalls)
	}
}
