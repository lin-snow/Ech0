package entity

import (
	"encoding/json"
	"time"
)

// Notification is one user-facing fact. It is append-only: readers change
// their own recipient row, never the notification itself.
//
// Kind is opaque here on purpose. The catalog of kinds, their payload shapes,
// audiences, and default channels belongs to the notification feature; the
// entity only guarantees that a stored notification names a kind and carries a
// versioned payload.
type Notification struct {
	Base[NotificationID]

	Kind           string
	Category       NotificationCategory
	ActorID        *UserID
	SubjectType    string
	SubjectID      string
	Payload        json.RawMessage
	PayloadVersion int
}

// NotificationPayloadVersion is the current payload schema version written by
// the application. A reader rejects a version it does not understand.
const NotificationPayloadVersion = 1

// NotificationRecipient is one user's copy of a notification. It is the
// in-app inbox row: read state is per recipient, never on the notification.
type NotificationRecipient struct {
	NotificationID NotificationID
	UserID         UserID
	ReadAt         *time.Time
	ArchivedAt     *time.Time
	CreatedAt      time.Time
}

// NotificationDelivery is one outbound attempt track. In-app delivery is the
// recipient row itself and never appears here.
type NotificationDelivery struct {
	NotificationID NotificationID
	UserID         UserID
	Channel        NotificationChannel
	Status         NotificationDeliveryStatus
	Attempts       int
	NextAttemptAt  time.Time
	LastError      string
	SentAt         *time.Time
}

// NotificationPreference is one user's override for one category and channel.
// Only outbound channels are configurable; the inbox row itself is always
// written. A missing row means "follow the site policy".
type NotificationPreference struct {
	UserID    UserID
	Category  NotificationCategory
	Channel   NotificationChannel
	Enabled   bool
	UpdatedAt time.Time
}

// NotificationCategory groups notifications for preferences and pruning.
type NotificationCategory string

const (
	NotificationCategoryComment  NotificationCategory = "comment"
	NotificationCategoryLike     NotificationCategory = "like"
	NotificationCategoryAccount  NotificationCategory = "account"
	NotificationCategorySecurity NotificationCategory = "security"
	NotificationCategorySystem   NotificationCategory = "system"
)

func (c NotificationCategory) Valid() bool {
	switch c {
	case NotificationCategoryComment, NotificationCategoryLike, NotificationCategoryAccount,
		NotificationCategorySecurity, NotificationCategorySystem:
		return true
	default:
		return false
	}
}

// NotificationChannel is an outbound delivery channel. Push and SMS are
// declared vocabulary only; no implementation routes to them yet.
type NotificationChannel string

const (
	NotificationChannelEmail NotificationChannel = "email"
	NotificationChannelPush  NotificationChannel = "push"
	NotificationChannelSMS   NotificationChannel = "sms"
)

func (c NotificationChannel) Valid() bool {
	switch c {
	case NotificationChannelEmail, NotificationChannelPush, NotificationChannelSMS:
		return true
	default:
		return false
	}
}

// NotificationDeliveryStatus is the lifecycle of one outbound delivery.
type NotificationDeliveryStatus string

const (
	NotificationDeliveryPending NotificationDeliveryStatus = "pending"
	NotificationDeliverySending NotificationDeliveryStatus = "sending"
	NotificationDeliverySent    NotificationDeliveryStatus = "sent"
	NotificationDeliveryFailed  NotificationDeliveryStatus = "failed"
)

func (s NotificationDeliveryStatus) Valid() bool {
	switch s {
	case NotificationDeliveryPending, NotificationDeliverySending,
		NotificationDeliverySent, NotificationDeliveryFailed:
		return true
	default:
		return false
	}
}
