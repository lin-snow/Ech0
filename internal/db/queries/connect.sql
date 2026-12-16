-- name: CreateConnectPeer :exec
INSERT INTO connect_peers (
  id, instance_id, url, name, description, logo_url, version, locale,
  status, last_error, enabled, last_probe_at, created_at, updated_at
) VALUES (
  sqlc.arg(id), sqlc.arg(instance_id), sqlc.arg(url), sqlc.arg(name),
  sqlc.arg(description), sqlc.arg(logo_url), sqlc.arg(version), sqlc.arg(locale),
  sqlc.arg(status), sqlc.arg(last_error), sqlc.arg(enabled),
  sqlc.narg(last_probe_at), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: GetConnectPeer :one
SELECT * FROM connect_peers WHERE id = sqlc.arg(id);

-- name: GetConnectPeerByURL :one
SELECT * FROM connect_peers WHERE url = sqlc.arg(url);

-- name: GetConnectPeerByInstanceID :one
SELECT * FROM connect_peers WHERE instance_id = sqlc.arg(instance_id);

-- name: ListConnectPeers :many
SELECT * FROM connect_peers ORDER BY created_at DESC, id DESC;

-- name: ListEnabledConnectPeers :many
SELECT * FROM connect_peers WHERE enabled = 1 ORDER BY created_at DESC, id DESC;

-- name: UpdateConnectPeerProfile :execrows
UPDATE connect_peers SET
  url         = sqlc.arg(url),
  name        = sqlc.arg(name),
  description = sqlc.arg(description),
  logo_url    = sqlc.arg(logo_url),
  version     = sqlc.arg(version),
  locale      = sqlc.arg(locale),
  status      = sqlc.arg(status),
  last_error  = sqlc.arg(last_error),
  last_probe_at = sqlc.narg(last_probe_at),
  updated_at  = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: UpdateConnectPeerStatus :execrows
UPDATE connect_peers SET
  status        = sqlc.arg(status),
  last_error    = sqlc.arg(last_error),
  last_probe_at = sqlc.narg(last_probe_at),
  updated_at    = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: DeleteConnectPeer :execrows
DELETE FROM connect_peers WHERE id = sqlc.arg(id);
