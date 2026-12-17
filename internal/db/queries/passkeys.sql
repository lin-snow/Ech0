-- name: CreatePasskey :exec
INSERT INTO webauthn_credentials (
  id, user_id, credential_id, public_key, sign_count, name, aaguid,
  transports, backup_eligible, backup_state, created_at, last_used_at
) VALUES (
  sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(credential_id), sqlc.arg(public_key),
  sqlc.arg(sign_count), sqlc.arg(name), sqlc.arg(aaguid),
  sqlc.arg(transports), sqlc.arg(backup_eligible),
  sqlc.arg(backup_state), sqlc.arg(created_at), sqlc.narg(last_used_at)
);

-- name: ListPasskeys :many
SELECT * FROM webauthn_credentials
WHERE user_id = sqlc.arg(user_id)
ORDER BY created_at ASC, id ASC;

-- name: UpdatePasskey :exec
UPDATE webauthn_credentials SET
  sign_count   = sqlc.arg(sign_count),
  backup_state = sqlc.arg(backup_state),
  last_used_at = sqlc.narg(last_used_at)
WHERE id = sqlc.arg(id);

-- name: RenamePasskey :execrows
UPDATE webauthn_credentials SET name = sqlc.arg(name)
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);

-- name: DeletePasskey :execrows
DELETE FROM webauthn_credentials
WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);

-- name: MarkPasskeyCompromised :exec
UPDATE webauthn_credentials SET compromised_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND compromised_at IS NULL;
