-- name: CreateOAuthCode :exec
INSERT INTO oauth_codes (
  code_hash, client_id, user_id, redirect_uri, scopes, audience,
  code_challenge, expires_at, created_at
) VALUES (
  sqlc.arg(code_hash), sqlc.arg(client_id), sqlc.arg(user_id),
  sqlc.arg(redirect_uri), sqlc.arg(scopes), sqlc.arg(audience),
  sqlc.arg(code_challenge), sqlc.arg(expires_at), sqlc.arg(created_at)
);

-- name: GetOAuthCode :one
SELECT client_id, user_id, redirect_uri, scopes, audience, code_challenge,
  expires_at, consumed_at, created_at
FROM oauth_codes WHERE code_hash = sqlc.arg(code_hash);

-- name: ConsumeOAuthCode :execrows
UPDATE oauth_codes SET consumed_at = sqlc.arg(now)
WHERE code_hash = sqlc.arg(code_hash) AND consumed_at IS NULL;

-- name: DeleteExpiredOAuthCodes :exec
DELETE FROM oauth_codes WHERE expires_at <= sqlc.arg(now);
