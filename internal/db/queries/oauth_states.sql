-- name: CreateOAuthLoginState :exec
INSERT INTO oauth_login_states (
  state_hash, provider, verifier, redirect_uri, expires_at, created_at, nonce,
  link_user_id, step_up_user_id, step_up_credential_id, return_to
) VALUES (
  sqlc.arg(state_hash), sqlc.arg(provider), sqlc.arg(verifier),
  sqlc.arg(redirect_uri), sqlc.arg(expires_at), sqlc.arg(created_at),
  sqlc.arg(nonce), sqlc.narg(link_user_id), sqlc.narg(step_up_user_id),
  sqlc.arg(step_up_credential_id), sqlc.arg(return_to)
);

-- name: GetOAuthLoginState :one
SELECT state_hash, provider, verifier, redirect_uri, expires_at, created_at, nonce,
  link_user_id, step_up_user_id, step_up_credential_id, return_to
FROM oauth_login_states
WHERE state_hash = sqlc.arg(state_hash) AND expires_at > sqlc.arg(now);

-- name: DeleteOAuthLoginState :exec
DELETE FROM oauth_login_states WHERE state_hash = sqlc.arg(state_hash);

-- name: DeleteExpiredOAuthLoginStates :exec
DELETE FROM oauth_login_states WHERE expires_at <= sqlc.arg(now);
