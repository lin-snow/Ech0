-- name: CreateCredential :exec
INSERT INTO credentials (
  id, user_id, kind, secret_hash, name, scopes, audience, client_id,
  expires_at, revoked_at, last_used_at, auth_at, created_at, updated_at
) VALUES (
  sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(kind), sqlc.arg(secret_hash),
  sqlc.arg(name), sqlc.arg(scopes), sqlc.arg(audience), sqlc.arg(client_id),
  sqlc.arg(expires_at), sqlc.narg(revoked_at), sqlc.narg(last_used_at),
  sqlc.arg(auth_at), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: GetCredential :one
SELECT * FROM credentials
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);

-- name: ResolveCredential :one
SELECT c.id, c.user_id, c.kind, c.secret_hash, c.name, c.scopes, c.audience,
  c.expires_at, c.revoked_at, c.last_used_at, c.auth_at, c.created_at, c.updated_at,
  u.role, u.status
FROM credentials c JOIN users u ON u.id = c.user_id
WHERE c.secret_hash = sqlc.arg(secret_hash)
  AND c.kind = sqlc.arg(kind)
  AND c.revoked_at IS NULL
  AND c.expires_at > sqlc.arg(now);

-- name: ListCredentials :many
SELECT * FROM credentials
WHERE user_id = sqlc.arg(user_id) AND revoked_at IS NULL
ORDER BY created_at DESC, id DESC;

-- name: RevokeCredential :execrows
UPDATE credentials SET revoked_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id) AND revoked_at IS NULL;

-- name: RevokeOtherCredentials :execrows
UPDATE credentials SET revoked_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE user_id = sqlc.arg(user_id) AND revoked_at IS NULL AND id <> sqlc.arg(except_id);

-- name: RevokeClientCredentials :execrows
UPDATE credentials SET revoked_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE user_id = sqlc.arg(user_id) AND client_id = sqlc.arg(client_id)
  AND client_id <> '' AND revoked_at IS NULL;

-- name: SetCredentialLastUsedAt :execrows
UPDATE credentials SET last_used_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND (last_used_at IS NULL OR last_used_at < sqlc.arg(now));

-- name: SetCredentialAuthAt :execrows
UPDATE credentials SET auth_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)
  AND kind = 'session' AND revoked_at IS NULL;

-- name: RevokeOtherSessions :execrows
UPDATE credentials SET revoked_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE user_id = sqlc.arg(user_id) AND kind = sqlc.arg(kind)
  AND revoked_at IS NULL AND id <> sqlc.arg(except_id);

-- name: DeleteExpiredCredentials :exec
DELETE FROM credentials WHERE expires_at <= sqlc.arg(now);
