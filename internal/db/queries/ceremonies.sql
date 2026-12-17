-- name: CreateCeremony :exec
INSERT INTO webauthn_sessions (ceremony_id, kind, user_id, data, expires_at, created_at)
VALUES (
  sqlc.arg(ceremony_id), sqlc.arg(kind), sqlc.narg(user_id), sqlc.arg(data),
  sqlc.arg(expires_at), sqlc.arg(created_at)
);

-- name: ConsumeCeremony :one
DELETE FROM webauthn_sessions
WHERE ceremony_id = sqlc.arg(ceremony_id) AND expires_at > sqlc.arg(now)
RETURNING kind, user_id, data, expires_at, created_at;

-- name: DeleteExpiredCeremonies :exec
DELETE FROM webauthn_sessions WHERE expires_at <= sqlc.arg(now);
