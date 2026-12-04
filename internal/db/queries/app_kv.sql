-- name: GetAppKV :one
SELECT namespace, key, value, expires_at, created_at, updated_at
FROM app_kv
WHERE namespace = ?1 AND key = ?2;

-- name: InsertAppKVIfAbsent :execrows
INSERT INTO app_kv (namespace, key, value, expires_at, created_at, updated_at)
VALUES (?1, ?2, ?3, ?4, ?5, ?5)
ON CONFLICT(namespace, key) DO NOTHING;

-- name: UpsertAppKV :exec
INSERT INTO app_kv (namespace, key, value, expires_at, created_at, updated_at)
VALUES (?1, ?2, ?3, ?4, ?5, ?5)
ON CONFLICT(namespace, key) DO UPDATE SET
  value = excluded.value,
  expires_at = excluded.expires_at,
  updated_at = excluded.updated_at;

-- name: DeleteAppKV :execrows
DELETE FROM app_kv WHERE namespace = ?1 AND key = ?2;

-- name: DeleteExpiredAppKV :execrows
DELETE FROM app_kv WHERE expires_at IS NOT NULL AND expires_at <= ?1;
