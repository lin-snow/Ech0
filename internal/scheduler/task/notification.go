package task

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/scheduler"
)

// NotificationDelivery is the outbound half of the notification feature: due
// deliveries are claimed and sent in small batches.
type NotificationDelivery interface {
	DeliverDue(context.Context, int) error
}

// NotificationPruner reclaims notifications older than the retention window.
// Recipient and delivery rows cascade with the fact.
type NotificationPruner interface {
	Prune(context.Context, time.Time) error
}

// Notifications is the notification work the scheduler drives.
type Notifications interface {
	NotificationDelivery
	NotificationPruner
}

// notificationRetention bounds the inbox and outbox. Notifications are
// operational, not archival; 180 days is long enough to cover a moderation
// backlog and short enough that the tables stay small.
const notificationRetention = 180 * 24 * time.Hour

func notificationsDeliver(svc NotificationDelivery) scheduler.Task {
	return scheduler.Task{
		Name:       "notifications.deliver",
		Schedule:   scheduler.Every(15 * time.Second),
		RunOnStart: true,
		Timeout:    time.Minute,
		Run: func(ctx context.Context) error {
			return svc.DeliverDue(ctx, 50)
		},
	}
}

func notificationsPrune(svc NotificationPruner) scheduler.Task {
	return scheduler.Task{
		Name:     "notifications.prune",
		Schedule: scheduler.Cron("30 1 * * *"),
		Timeout:  10 * time.Minute,
		Run: func(ctx context.Context) error {
			return svc.Prune(ctx, time.Now().Add(-notificationRetention))
		},
	}
}
