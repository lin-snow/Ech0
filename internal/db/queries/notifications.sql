-- name: CreateNotification :exec
INSERT INTO notifications (
  id, kind, category, actor_id, subject_type, subject_id,
  payload, payload_version, created_at
) VALUES (
  sqlc.arg(id), sqlc.arg(kind), sqlc.arg(category), sqlc.narg(actor_id),
  sqlc.arg(subject_type), sqlc.arg(subject_id), sqlc.arg(payload),
  sqlc.arg(payload_version), sqlc.arg(created_at)
);

-- name: GetNotification :one
SELECT * FROM notifications WHERE id = sqlc.arg(id);

-- name: CreateNotificationRecipient :exec
INSERT INTO notification_recipients (
  notification_id, user_id, read_at, archived_at, created_at
) VALUES (
  sqlc.arg(notification_id), sqlc.arg(user_id), sqlc.narg(read_at),
  sqlc.narg(archived_at), sqlc.arg(created_at)
);

-- name: GetNotificationRecipient :one
SELECT * FROM notification_recipients
WHERE notification_id = sqlc.arg(notification_id) AND user_id = sqlc.arg(user_id);

-- name: ListNotificationsForUser :many
SELECT
  n.id, n.kind, n.category, n.actor_id, n.subject_type, n.subject_id,
  n.payload, n.payload_version, n.created_at,
  r.read_at, r.archived_at
FROM notification_recipients AS r
JOIN notifications AS n ON n.id = r.notification_id
WHERE r.user_id = sqlc.arg(user_id)
  AND (sqlc.arg(unread_only) = 0 OR r.read_at IS NULL)
  AND (CAST(sqlc.narg(after_created_at) AS INTEGER) IS NULL
    OR n.created_at < CAST(sqlc.narg(after_created_at) AS INTEGER)
    OR (n.created_at = CAST(sqlc.narg(after_created_at) AS INTEGER)
      AND n.id < CAST(sqlc.narg(after_id) AS TEXT)))
ORDER BY n.created_at DESC, n.id DESC
LIMIT sqlc.arg(limit);

-- name: CountUnreadNotifications :one
SELECT COUNT(*) FROM notification_recipients
WHERE user_id = sqlc.arg(user_id) AND read_at IS NULL;

-- name: MarkNotificationRead :execrows
UPDATE notification_recipients
SET read_at = sqlc.arg(read_at)
WHERE notification_id = sqlc.arg(notification_id)
  AND user_id = sqlc.arg(user_id)
  AND read_at IS NULL;

-- name: MarkAllNotificationsRead :execrows
UPDATE notification_recipients
SET read_at = sqlc.arg(read_at)
WHERE user_id = sqlc.arg(user_id) AND read_at IS NULL;

-- name: CreateNotificationDelivery :exec
INSERT INTO notification_deliveries (
  notification_id, user_id, channel, status, attempts,
  next_attempt_at, last_error, sent_at
) VALUES (
  sqlc.arg(notification_id), sqlc.arg(user_id), sqlc.arg(channel),
  sqlc.arg(status), sqlc.arg(attempts), sqlc.arg(next_attempt_at),
  sqlc.arg(last_error), sqlc.narg(sent_at)
);

-- name: ListDueNotificationDeliveries :many
SELECT * FROM notification_deliveries
WHERE status = 'pending' AND next_attempt_at <= sqlc.arg(now)
ORDER BY next_attempt_at ASC
LIMIT sqlc.arg(limit);

-- name: ClaimNotificationDelivery :execrows
UPDATE notification_deliveries
SET status = 'sending'
WHERE notification_id = sqlc.arg(notification_id)
  AND user_id = sqlc.arg(user_id)
  AND channel = sqlc.arg(channel)
  AND status = 'pending';

-- name: SetNotificationDeliveryStatus :exec
UPDATE notification_deliveries
SET status = sqlc.arg(status),
    attempts = sqlc.arg(attempts),
    next_attempt_at = sqlc.arg(next_attempt_at),
    last_error = sqlc.arg(last_error),
    sent_at = sqlc.narg(sent_at)
WHERE notification_id = sqlc.arg(notification_id)
  AND user_id = sqlc.arg(user_id)
  AND channel = sqlc.arg(channel);

-- name: ResetSendingNotificationDeliveries :execrows
UPDATE notification_deliveries
SET status = 'pending'
WHERE status = 'sending';

-- name: DeleteNotificationsBefore :execrows
DELETE FROM notifications WHERE created_at < sqlc.arg(before);
