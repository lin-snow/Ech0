-- name: InsertAppKVIfAbsent :execrows
INSERT INTO app_kv (namespace, key, value, expires_at, created_at, updated_at)
VALUES (
  sqlc.arg(namespace), sqlc.arg(key), sqlc.arg(value),
  sqlc.narg(expires_at), sqlc.arg(created_at), sqlc.arg(updated_at)
)
ON CONFLICT(namespace, key) DO NOTHING;

-- name: UpsertAppKV :exec
INSERT INTO app_kv (namespace, key, value, expires_at, created_at, updated_at)
VALUES (
  sqlc.arg(namespace), sqlc.arg(key), sqlc.arg(value),
  sqlc.narg(expires_at), sqlc.arg(created_at), sqlc.arg(updated_at)
)
ON CONFLICT(namespace, key) DO UPDATE SET
  value = excluded.value,
  expires_at = excluded.expires_at,
  updated_at = excluded.updated_at;

-- name: GetAppKV :one
SELECT namespace, key, value, expires_at, created_at, updated_at
FROM app_kv
WHERE namespace = sqlc.arg(namespace) AND key = sqlc.arg(key);

-- name: DeleteAppKV :execrows
DELETE FROM app_kv
WHERE namespace = sqlc.arg(namespace) AND key = sqlc.arg(key);

-- name: DeleteExpiredAppKV :execrows
DELETE FROM app_kv
WHERE expires_at IS NOT NULL AND expires_at <= CAST(sqlc.arg(now) AS INTEGER);
