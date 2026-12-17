-- name: ListNotificationPreferences :many
SELECT * FROM notification_preferences
WHERE user_id = sqlc.arg(user_id)
ORDER BY category ASC, channel ASC;

-- name: GetNotificationPreference :one
SELECT * FROM notification_preferences
WHERE user_id = sqlc.arg(user_id)
  AND category = sqlc.arg(category)
  AND channel = sqlc.arg(channel);

-- name: UpsertNotificationPreference :exec
INSERT INTO notification_preferences (
  user_id, category, channel, enabled, updated_at
) VALUES (
  sqlc.arg(user_id), sqlc.arg(category), sqlc.arg(channel),
  sqlc.arg(enabled), sqlc.arg(updated_at)
)
ON CONFLICT (user_id, category, channel) DO UPDATE SET
  enabled = excluded.enabled,
  updated_at = excluded.updated_at;

-- name: DeleteNotificationPreference :exec
DELETE FROM notification_preferences
WHERE user_id = sqlc.arg(user_id)
  AND category = sqlc.arg(category)
  AND channel = sqlc.arg(channel);
