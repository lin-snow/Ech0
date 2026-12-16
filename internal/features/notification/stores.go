package notification

import (
	"context"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
)

// InboxItem is one notification as its recipient sees it. The read state is
// the recipient row, never the notification.
type InboxItem struct {
	Notification entity.Notification
	ReadAt       *time.Time
	ArchivedAt   *time.Time
}

// ListQuery is one inbox page request. After is the opaque keyset cursor.
type ListQuery struct {
	After      *pagination.Key
	Limit      int
	UnreadOnly bool
}

// Store is the persistence surface the notification feature needs. The SQL
// implementation lives in internal/repository.
type Store interface {
	Create(ctx context.Context, n entity.Notification,
		recipients []entity.NotificationRecipient,
		deliveries []entity.NotificationDelivery) error

	Get(ctx context.Context, id entity.NotificationID) (entity.Notification, error)
	ListForUser(ctx context.Context, userID entity.UserID, q ListQuery) ([]InboxItem, *pagination.Key, error)
	UnreadCount(ctx context.Context, userID entity.UserID) (int, error)
	GetForUser(ctx context.Context, userID entity.UserID, id entity.NotificationID) (InboxItem, error)

	MarkRead(ctx context.Context, userID entity.UserID, id entity.NotificationID, at time.Time) error
	MarkAllRead(ctx context.Context, userID entity.UserID, at time.Time) (int, error)

	ListDueDeliveries(ctx context.Context, now time.Time, limit int) ([]entity.NotificationDelivery, error)
	ClaimDelivery(ctx context.Context, d entity.NotificationDelivery) (bool, error)
	SetDeliveryStatus(ctx context.Context, d entity.NotificationDelivery) error
	ResetSendingDeliveries(ctx context.Context) error

	ListPreferences(ctx context.Context, userID entity.UserID) ([]entity.NotificationPreference, error)
	GetPreference(ctx context.Context, userID entity.UserID,
		category entity.NotificationCategory, channel entity.NotificationChannel) (entity.NotificationPreference, bool, error)
	SetPreference(ctx context.Context, preference entity.NotificationPreference) error
	DeletePreference(ctx context.Context, userID entity.UserID,
		category entity.NotificationCategory, channel entity.NotificationChannel) error

	DeleteBefore(ctx context.Context, before time.Time) error
}
