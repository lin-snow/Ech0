-- name: CreateAuthIdentity :exec
INSERT INTO auth_identities (id, user_id, provider, subject, created_at)
VALUES (
  sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(provider),
  sqlc.arg(subject), sqlc.arg(created_at)
);

-- name: GetAuthIdentity :one
SELECT id, user_id, provider, subject, created_at
FROM auth_identities
WHERE provider = sqlc.arg(provider) AND subject = sqlc.arg(subject);

-- name: CountAuthIdentitiesByUser :one
SELECT COUNT(*)
FROM auth_identities
WHERE user_id = sqlc.arg(user_id);

-- name: ListAuthIdentitiesByUser :many
SELECT id, user_id, provider, subject, created_at
FROM auth_identities
WHERE user_id = sqlc.arg(user_id)
ORDER BY created_at ASC, id ASC;

-- name: DeleteAuthIdentity :execrows
DELETE FROM auth_identities
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);
