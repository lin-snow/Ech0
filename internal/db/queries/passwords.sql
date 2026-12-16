-- name: UpsertPassword :exec
INSERT INTO user_passwords (user_id, password_hash, updated_at)
VALUES (sqlc.arg(user_id), sqlc.arg(password_hash), sqlc.arg(updated_at))
ON CONFLICT(user_id) DO UPDATE SET
  password_hash = excluded.password_hash,
  updated_at    = excluded.updated_at;

-- name: GetPassword :one
SELECT password_hash, updated_at
FROM user_passwords
WHERE user_id = sqlc.arg(user_id);

-- name: DeletePassword :exec
DELETE FROM user_passwords WHERE user_id = sqlc.arg(user_id);
