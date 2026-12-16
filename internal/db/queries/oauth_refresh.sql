-- name: CreateRefreshToken :exec
INSERT INTO oauth_refresh_tokens (
  token_hash, family_id, client_id, user_id, scopes, audience,
  status, expires_at, created_at
) VALUES (
  sqlc.arg(token_hash), sqlc.arg(family_id), sqlc.arg(client_id), sqlc.arg(user_id),
  sqlc.arg(scopes), sqlc.arg(audience), 'active',
  sqlc.arg(expires_at), sqlc.arg(created_at)
);

-- name: GetRefreshToken :one
SELECT family_id, client_id, user_id, scopes, audience, status, expires_at, created_at
FROM oauth_refresh_tokens WHERE token_hash = sqlc.arg(token_hash);

-- name: RotateRefreshToken :execrows
UPDATE oauth_refresh_tokens SET status = 'rotated', rotated_at = sqlc.arg(now)
WHERE token_hash = sqlc.arg(token_hash) AND status = 'active';

-- name: RevokeTokenFamily :exec
UPDATE oauth_refresh_tokens SET
  status     = 'revoked',
  revoked_at = sqlc.arg(now)
WHERE family_id = sqlc.arg(family_id) AND status IN ('active', 'rotated');

-- name: RevokeClientRefreshTokens :execrows
UPDATE oauth_refresh_tokens SET
  status     = 'revoked',
  revoked_at = sqlc.arg(now)
WHERE client_id = sqlc.arg(client_id) AND user_id = sqlc.arg(user_id)
  AND status IN ('active', 'rotated');

-- name: DeleteExpiredRefreshTokens :exec
DELETE FROM oauth_refresh_tokens WHERE expires_at <= sqlc.arg(now);
