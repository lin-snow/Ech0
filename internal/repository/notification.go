package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/notification"
	"github.com/lin-snow/ech0/internal/pagination"
)

// Notifications stores the notification fact, every recipient's inbox row, and
// the per-channel outbox. Read state lives on the recipient row.
type Notifications struct{ kernel }

// Create writes the fact and its recipient/delivery rows atomically, so an
// inbox row can never point at a missing notification.
func (r *Notifications) Create(ctx context.Context, n entity.Notification,
	recipients []entity.NotificationRecipient,
	deliveries []entity.NotificationDelivery,
) error {
	return r.withTx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.CreateNotification(ctx, sqlcgen.CreateNotificationParams{
			ID:             n.ID.String(),
			Kind:           n.Kind,
			Category:       string(n.Category),
			ActorID:        userIDValue(n.ActorID),
			SubjectType:    n.SubjectType,
			SubjectID:      n.SubjectID,
			Payload:        string(n.Payload),
			PayloadVersion: int64(n.PayloadVersion),
			CreatedAt:      n.CreatedAt.UnixMilli(),
		}); err != nil {
			return wrap(err)
		}
		for _, recipient := range recipients {
			if err := q.CreateNotificationRecipient(ctx, sqlcgen.CreateNotificationRecipientParams{
				NotificationID: n.ID.String(),
				UserID:         recipient.UserID.String(),
				ReadAt:         millis(recipient.ReadAt),
				ArchivedAt:     millis(recipient.ArchivedAt),
				CreatedAt:      recipient.CreatedAt.UnixMilli(),
			}); err != nil {
				return wrap(err)
			}
		}
		for _, delivery := range deliveries {
			if err := q.CreateNotificationDelivery(ctx, sqlcgen.CreateNotificationDeliveryParams{
				NotificationID: n.ID.String(),
				UserID:         delivery.UserID.String(),
				Channel:        string(delivery.Channel),
				Status:         string(delivery.Status),
				Attempts:       int64(delivery.Attempts),
				NextAttemptAt:  delivery.NextAttemptAt.UnixMilli(),
				LastError:      delivery.LastError,
				SentAt:         millis(delivery.SentAt),
			}); err != nil {
				return wrap(err)
			}
		}
		return nil
	})
}

func (r *Notifications) Get(ctx context.Context, id entity.NotificationID) (entity.Notification, error) {
	row, err := r.q.GetNotification(ctx, id.String())
	if err != nil {
		return entity.Notification{}, wrap(err)
	}
	return notificationFromRow(row)
}

// ListForUser returns one keyset page of the caller's inbox, newest first.
func (r *Notifications) ListForUser(ctx context.Context, userID entity.UserID, q notification.ListQuery) ([]notification.InboxItem, *pagination.Key, error) {
	if q.Limit <= 0 {
		return nil, nil, nil
	}
	params := sqlcgen.ListNotificationsForUserParams{
		UserID:     userID.String(),
		UnreadOnly: unreadFlag(q.UnreadOnly),
		Limit:      int64(q.Limit) + 1,
	}
	if q.After != nil {
		params.AfterCreatedAt = &q.After.Sort
		params.AfterID = &q.After.ID
	}
	rows, err := r.q.ListNotificationsForUser(ctx, params)
	if err != nil {
		return nil, nil, wrap(err)
	}
	items := make([]notification.InboxItem, 0, len(rows))
	for _, row := range rows {
		item, err := inboxItemFromRow(row)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, item)
	}
	page := pagination.NewPage(items, q.Limit, func(item notification.InboxItem) pagination.Key {
		return pagination.Key{
			Sort: item.Notification.CreatedAt.UnixMilli(),
			ID:   item.Notification.ID.String(),
		}
	})
	return page.Items, page.Next, nil
}

func (r *Notifications) UnreadCount(ctx context.Context, userID entity.UserID) (int, error) {
	count, err := r.q.CountUnreadNotifications(ctx, userID.String())
	if err != nil {
		return 0, wrap(err)
	}
	return int(count), nil
}

// GetForUser returns one inbox view, or entity.ErrNotFound when the caller is
// not a recipient.
func (r *Notifications) GetForUser(ctx context.Context, userID entity.UserID, id entity.NotificationID) (notification.InboxItem, error) {
	recipient, err := r.q.GetNotificationRecipient(ctx, sqlcgen.GetNotificationRecipientParams{
		NotificationID: id.String(),
		UserID:         userID.String(),
	})
	if err != nil {
		return notification.InboxItem{}, wrap(err)
	}
	fact, err := r.Get(ctx, id)
	if err != nil {
		return notification.InboxItem{}, err
	}
	return notification.InboxItem{
		Notification: fact,
		ReadAt:       timePtr(recipient.ReadAt),
		ArchivedAt:   timePtr(recipient.ArchivedAt),
	}, nil
}

// MarkRead marks one recipient row read. A row that is already read is not an
// error; only a missing row is.
func (r *Notifications) MarkRead(ctx context.Context, userID entity.UserID, id entity.NotificationID, at time.Time) error {
	n, err := r.q.MarkNotificationRead(ctx, sqlcgen.MarkNotificationReadParams{
		ReadAt:         millis(&at),
		NotificationID: id.String(),
		UserID:         userID.String(),
	})
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return r.assertRecipient(ctx, userID, id)
	}
	return nil
}

func (r *Notifications) MarkAllRead(ctx context.Context, userID entity.UserID, at time.Time) (int, error) {
	n, err := r.q.MarkAllNotificationsRead(ctx, sqlcgen.MarkAllNotificationsReadParams{
		ReadAt: millis(&at),
		UserID: userID.String(),
	})
	if err != nil {
		return 0, wrap(err)
	}
	return int(n), nil
}

func (r *Notifications) ListDueDeliveries(ctx context.Context, now time.Time, limit int) ([]entity.NotificationDelivery, error) {
	rows, err := r.q.ListDueNotificationDeliveries(ctx, sqlcgen.ListDueNotificationDeliveriesParams{
		Now:   now.UnixMilli(),
		Limit: int64(limit),
	})
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]entity.NotificationDelivery, 0, len(rows))
	for _, row := range rows {
		delivery, err := deliveryFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, delivery)
	}
	return out, nil
}

// ClaimDelivery flips one pending row to sending. Only one worker can win.
func (r *Notifications) ClaimDelivery(ctx context.Context, d entity.NotificationDelivery) (bool, error) {
	n, err := r.q.ClaimNotificationDelivery(ctx, sqlcgen.ClaimNotificationDeliveryParams{
		NotificationID: d.NotificationID.String(),
		UserID:         d.UserID.String(),
		Channel:        string(d.Channel),
	})
	if err != nil {
		return false, wrap(err)
	}
	return n == 1, nil
}

func (r *Notifications) SetDeliveryStatus(ctx context.Context, d entity.NotificationDelivery) error {
	return wrap(r.q.SetNotificationDeliveryStatus(ctx, sqlcgen.SetNotificationDeliveryStatusParams{
		Status:         string(d.Status),
		Attempts:       int64(d.Attempts),
		NextAttemptAt:  d.NextAttemptAt.UnixMilli(),
		LastError:      d.LastError,
		SentAt:         millis(d.SentAt),
		NotificationID: d.NotificationID.String(),
		UserID:         d.UserID.String(),
		Channel:        string(d.Channel),
	}))
}

// ResetSendingDeliveries recovers rows left in sending by a crashed worker.
func (r *Notifications) ResetSendingDeliveries(ctx context.Context) error {
	_, err := r.q.ResetSendingNotificationDeliveries(ctx)
	return wrap(err)
}

func (r *Notifications) DeleteBefore(ctx context.Context, before time.Time) error {
	_, err := r.q.DeleteNotificationsBefore(ctx, before.UnixMilli())
	return wrap(err)
}

// ListPreferences returns the caller's overrides. Missing combinations follow
// the site policy and are not stored.
func (r *Notifications) ListPreferences(ctx context.Context, userID entity.UserID) ([]entity.NotificationPreference, error) {
	rows, err := r.q.ListNotificationPreferences(ctx, userID.String())
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]entity.NotificationPreference, 0, len(rows))
	for _, row := range rows {
		preference, err := preferenceFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, preference)
	}
	return out, nil
}

func (r *Notifications) GetPreference(ctx context.Context, userID entity.UserID,
	category entity.NotificationCategory, channel entity.NotificationChannel,
) (entity.NotificationPreference, bool, error) {
	row, err := r.q.GetNotificationPreference(ctx, sqlcgen.GetNotificationPreferenceParams{
		UserID:   userID.String(),
		Category: string(category),
		Channel:  string(channel),
	})
	if err != nil {
		err = wrap(err)
		if errors.Is(err, entity.ErrNotFound) {
			return entity.NotificationPreference{}, false, nil
		}
		return entity.NotificationPreference{}, false, err
	}
	preference, err := preferenceFromRow(row)
	if err != nil {
		return entity.NotificationPreference{}, false, err
	}
	return preference, true, nil
}

func (r *Notifications) SetPreference(ctx context.Context, preference entity.NotificationPreference) error {
	return wrap(r.q.UpsertNotificationPreference(ctx, sqlcgen.UpsertNotificationPreferenceParams{
		UserID:    preference.UserID.String(),
		Category:  string(preference.Category),
		Channel:   string(preference.Channel),
		Enabled:   boolInt(preference.Enabled),
		UpdatedAt: preference.UpdatedAt.UnixMilli(),
	}))
}

func (r *Notifications) DeletePreference(ctx context.Context, userID entity.UserID,
	category entity.NotificationCategory, channel entity.NotificationChannel,
) error {
	return wrap(r.q.DeleteNotificationPreference(ctx, sqlcgen.DeleteNotificationPreferenceParams{
		UserID:   userID.String(),
		Category: string(category),
		Channel:  string(channel),
	}))
}

// assertRecipient distinguishes "already read" from "not a recipient".
func (r *Notifications) assertRecipient(ctx context.Context, userID entity.UserID, id entity.NotificationID) error {
	_, err := r.q.GetNotificationRecipient(ctx, sqlcgen.GetNotificationRecipientParams{
		NotificationID: id.String(),
		UserID:         userID.String(),
	})
	return wrap(err)
}

func notificationFromRow(row sqlcgen.Notification) (entity.Notification, error) {
	parsed, ok := entity.ParseNotificationID(row.ID)
	if !ok {
		return entity.Notification{}, fmt.Errorf("repository: bad notification id %q", row.ID)
	}
	var actor *entity.UserID
	if row.ActorID != nil && *row.ActorID != "" {
		id, ok := entity.ParseUserID(*row.ActorID)
		if !ok {
			return entity.Notification{}, fmt.Errorf("repository: bad notification actor id %q", *row.ActorID)
		}
		actor = &id
	}
	return entity.Notification{
		Base:           entity.Base[entity.NotificationID]{ID: parsed, CreatedAt: time.UnixMilli(row.CreatedAt)},
		Kind:           row.Kind,
		Category:       entity.NotificationCategory(row.Category),
		ActorID:        actor,
		SubjectType:    row.SubjectType,
		SubjectID:      row.SubjectID,
		Payload:        []byte(row.Payload),
		PayloadVersion: int(row.PayloadVersion),
	}, nil
}

func inboxItemFromRow(row sqlcgen.ListNotificationsForUserRow) (notification.InboxItem, error) {
	parsed, ok := entity.ParseNotificationID(row.ID)
	if !ok {
		return notification.InboxItem{}, fmt.Errorf("repository: bad notification id %q", row.ID)
	}
	var actor *entity.UserID
	if row.ActorID != nil && *row.ActorID != "" {
		id, ok := entity.ParseUserID(*row.ActorID)
		if !ok {
			return notification.InboxItem{}, fmt.Errorf("repository: bad notification actor id %q", *row.ActorID)
		}
		actor = &id
	}
	return notification.InboxItem{
		Notification: entity.Notification{
			Base:           entity.Base[entity.NotificationID]{ID: parsed, CreatedAt: time.UnixMilli(row.CreatedAt)},
			Kind:           row.Kind,
			Category:       entity.NotificationCategory(row.Category),
			ActorID:        actor,
			SubjectType:    row.SubjectType,
			SubjectID:      row.SubjectID,
			Payload:        []byte(row.Payload),
			PayloadVersion: int(row.PayloadVersion),
		},
		ReadAt:     timePtr(row.ReadAt),
		ArchivedAt: timePtr(row.ArchivedAt),
	}, nil
}

func deliveryFromRow(row sqlcgen.NotificationDelivery) (entity.NotificationDelivery, error) {
	nid, ok := entity.ParseNotificationID(row.NotificationID)
	if !ok {
		return entity.NotificationDelivery{}, fmt.Errorf("repository: bad delivery notification id %q", row.NotificationID)
	}
	uid, ok := entity.ParseUserID(row.UserID)
	if !ok {
		return entity.NotificationDelivery{}, fmt.Errorf("repository: bad delivery user id %q", row.UserID)
	}
	return entity.NotificationDelivery{
		NotificationID: nid,
		UserID:         uid,
		Channel:        entity.NotificationChannel(row.Channel),
		Status:         entity.NotificationDeliveryStatus(row.Status),
		Attempts:       int(row.Attempts),
		NextAttemptAt:  time.UnixMilli(row.NextAttemptAt),
		LastError:      row.LastError,
		SentAt:         timePtr(row.SentAt),
	}, nil
}

func preferenceFromRow(row sqlcgen.NotificationPreference) (entity.NotificationPreference, error) {
	userID, ok := entity.ParseUserID(row.UserID)
	if !ok {
		return entity.NotificationPreference{}, fmt.Errorf("repository: bad preference user id %q", row.UserID)
	}
	return entity.NotificationPreference{
		UserID:    userID,
		Category:  entity.NotificationCategory(row.Category),
		Channel:   entity.NotificationChannel(row.Channel),
		Enabled:   row.Enabled != 0,
		UpdatedAt: time.UnixMilli(row.UpdatedAt),
	}, nil
}

func userIDValue(id *entity.UserID) *string {
	if id == nil {
		return nil
	}
	v := id.String()
	return &v
}

func timePtr(ms *int64) *time.Time {
	if ms == nil {
		return nil
	}
	value := time.UnixMilli(*ms)
	return &value
}

// unreadFlag is the 0/1 the query's sqlc.arg produced as interface{}.
func unreadFlag(value bool) any {
	if value {
		return 1
	}
	return 0
}
