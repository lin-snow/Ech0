-- name: CreateWebhook :exec
INSERT INTO webhooks (
  id, name, url, secret, events, enabled,
  last_status_code, last_error, last_attempt_at, version, created_at, updated_at
) VALUES (
  sqlc.arg(id), sqlc.arg(name), sqlc.arg(url), sqlc.arg(secret),
  sqlc.arg(events), sqlc.arg(enabled),
  sqlc.arg(last_status_code), sqlc.arg(last_error), sqlc.arg(last_attempt_at),
  sqlc.arg(version), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: GetWebhook :one
SELECT * FROM webhooks WHERE id = sqlc.arg(id);

-- name: ListWebhooks :many
SELECT * FROM webhooks ORDER BY created_at DESC, id DESC;

-- name: UpdateWebhook :execrows
UPDATE webhooks SET
  name       = sqlc.arg(name),
  url        = sqlc.arg(url),
  events     = sqlc.arg(events),
  enabled    = sqlc.arg(enabled),
  updated_at = sqlc.arg(updated_at),
  version    = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(version);

-- name: UpdateWebhookSecret :execrows
UPDATE webhooks SET
  secret     = sqlc.arg(secret),
  updated_at = sqlc.arg(updated_at),
  version    = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(version);

-- name: UpdateWebhookStatus :execrows
UPDATE webhooks SET
  last_status_code = sqlc.arg(last_status_code),
  last_error      = sqlc.arg(last_error),
  last_attempt_at = sqlc.arg(last_attempt_at)
WHERE id = sqlc.arg(id);

-- name: DeleteWebhook :execrows
DELETE FROM webhooks WHERE id = sqlc.arg(id);
