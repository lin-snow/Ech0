-- name: InsertSettingIfAbsent :execrows
INSERT INTO settings (
  key, value, revision, applied_revision, apply_error, applied_at, updated_at, updated_by
) VALUES (
  sqlc.arg(key), sqlc.arg(value), 1, 0, '', NULL, sqlc.arg(updated_at), sqlc.arg(updated_by)
)
ON CONFLICT(key) DO NOTHING;

-- name: GetSetting :one
SELECT * FROM settings WHERE key = sqlc.arg(key);

-- name: ListSettings :many
SELECT * FROM settings ORDER BY key;

-- name: UpdateSettingCAS :execrows
UPDATE settings SET
  value       = sqlc.arg(value),
  revision    = revision + 1,
  apply_error = '',
  applied_at  = NULL,
  updated_at  = sqlc.arg(updated_at),
  updated_by  = sqlc.arg(updated_by)
WHERE key = sqlc.arg(key) AND revision = sqlc.arg(revision);

-- name: SetSettingApplied :execrows
UPDATE settings SET
  applied_revision = sqlc.arg(revision),
  apply_error      = '',
  applied_at       = sqlc.arg(applied_at)
WHERE key = sqlc.arg(key)
  AND revision = sqlc.arg(revision)
  AND applied_revision < sqlc.arg(revision);

-- name: SetSettingApplyError :execrows
UPDATE settings SET apply_error = sqlc.arg(apply_error)
WHERE key = sqlc.arg(key) AND revision = sqlc.arg(revision);
