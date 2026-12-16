-- name: CreateDeviceCode :exec
INSERT INTO device_codes (
  device_hash, user_code, user_id, scopes, audience, client_id, status,
  interval_seconds, expires_at, last_polled_at, created_at, approved_at
) VALUES (
  sqlc.arg(device_hash), sqlc.arg(user_code), sqlc.narg(user_id),
  sqlc.arg(scopes), sqlc.arg(audience), sqlc.arg(client_id), sqlc.arg(status),
  sqlc.arg(interval_seconds), sqlc.arg(expires_at),
  sqlc.narg(last_polled_at), sqlc.arg(created_at), sqlc.narg(approved_at)
);

-- name: GetDeviceCodeByHash :one
SELECT * FROM device_codes WHERE device_hash = sqlc.arg(device_hash);

-- name: GetDeviceCodeByUserCode :one
SELECT * FROM device_codes WHERE user_code = sqlc.arg(user_code);

-- name: ApproveDeviceCode :execrows
UPDATE device_codes SET user_id = sqlc.arg(user_id), status = 'approved', approved_at = sqlc.arg(now)
WHERE device_hash = sqlc.arg(device_hash) AND status = 'pending' AND expires_at > sqlc.arg(now);

-- name: ClaimDeviceCode :one
UPDATE device_codes SET status = 'consumed'
WHERE device_hash = sqlc.arg(device_hash) AND status = 'approved' AND expires_at > sqlc.arg(now)
RETURNING *;

-- name: SetDeviceCodeLastPolledAt :exec
UPDATE device_codes SET last_polled_at = sqlc.arg(now)
WHERE device_hash = sqlc.arg(device_hash);

-- name: ExpireDeviceCode :exec
UPDATE device_codes SET status = 'expired'
WHERE device_hash = sqlc.arg(device_hash) AND expires_at <= sqlc.arg(now);

-- name: DeleteExpiredDeviceCodes :exec
DELETE FROM device_codes WHERE expires_at <= sqlc.arg(now);
