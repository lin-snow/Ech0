-- name: CreateUser :exec
INSERT INTO users (
  id, username, nickname, email, role, status, avatar_file_id, locale, timezone,
  version, created_at, updated_at
) VALUES (
  sqlc.arg(id), sqlc.arg(username), sqlc.arg(nickname), sqlc.arg(email), sqlc.arg(role),
  sqlc.arg(status), sqlc.narg(avatar_file_id), sqlc.arg(locale),
  sqlc.arg(timezone), sqlc.arg(version), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: InsertOwnerIfAbsent :execrows
INSERT INTO users (
  id, username, nickname, email, role, status, avatar_file_id, locale, timezone,
  version, created_at, updated_at
)
SELECT
  sqlc.arg(id), sqlc.arg(username), sqlc.arg(nickname), sqlc.arg(email), 'owner', 'active', NULL,
  sqlc.arg(locale), sqlc.arg(timezone), sqlc.arg(version),
  sqlc.arg(created_at), sqlc.arg(updated_at)
WHERE NOT EXISTS (SELECT 1 FROM users WHERE role = 'owner');

-- name: GetUser :one
SELECT * FROM users WHERE id = sqlc.arg(id);

-- name: GetOwner :one
SELECT * FROM users
WHERE role = 'owner' AND status = 'active'
ORDER BY created_at ASC, id ASC
LIMIT 1;

-- name: GetUserByUsername :one
SELECT * FROM users WHERE lower(username) = lower(sqlc.arg(username));

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE email <> '' AND lower(email) = lower(sqlc.arg(email));

-- name: GetUsersByIDs :many
SELECT * FROM users WHERE id IN (sqlc.slice(ids));

-- name: ListUsersPage :many
SELECT * FROM users
WHERE (CAST(sqlc.narg(after_created_at) AS INTEGER) IS NULL
    OR created_at < CAST(sqlc.narg(after_created_at) AS INTEGER)
    OR (created_at = CAST(sqlc.narg(after_created_at) AS INTEGER)
      AND id < CAST(sqlc.narg(after_id) AS TEXT)))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(limit);

-- name: ListUsersByRoles :many
SELECT * FROM users
WHERE role IN (sqlc.slice(roles)) AND status = 'active'
ORDER BY created_at ASC, id ASC;

-- name: CountUsers :one
SELECT COUNT(*) FROM users;

-- name: UpdateUserStatus :execrows
UPDATE users SET status = sqlc.arg(status), updated_at = sqlc.arg(now), version = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(expected_version);

-- name: UpdateUserRole :execrows
UPDATE users SET role = sqlc.arg(role), updated_at = sqlc.arg(now), version = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(expected_version);

-- name: UpdateUserProfile :execrows
UPDATE users SET
  username       = sqlc.arg(username),
  nickname       = sqlc.arg(nickname),
  email          = sqlc.arg(email),
  avatar_file_id = sqlc.narg(avatar_file_id),
  locale         = sqlc.arg(locale),
  timezone       = sqlc.arg(timezone),
  updated_at     = sqlc.arg(now),
  version        = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(expected_version);

-- name: DemoteOwner :execrows
UPDATE users SET role = 'admin', updated_at = sqlc.arg(now), version = version + 1
WHERE id = sqlc.arg(id) AND role = 'owner' AND version = sqlc.arg(expected_version);

-- name: PromoteOwner :execrows
UPDATE users SET role = 'owner', updated_at = sqlc.arg(now), version = version + 1
WHERE id = sqlc.arg(id) AND role = 'admin' AND version = sqlc.arg(expected_version);

-- name: ClearUserAvatar :exec
UPDATE users SET avatar_file_id = NULL WHERE id = sqlc.arg(id);

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = sqlc.arg(id) AND role <> 'owner';
