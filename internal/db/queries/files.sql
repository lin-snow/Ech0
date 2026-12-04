-- Queries are written in the SQLite spelling; the Postgres set will be a
-- separate directory because placeholders and types differ.

-- name: InsertFile :exec
INSERT INTO files (
  id, uploader_id, kind, name, mime_type, size, checksum,
  storage_id, storage_key, url, version, created_at, updated_at
) VALUES (
  sqlc.arg(id), sqlc.arg(uploader_id), sqlc.arg(kind), sqlc.arg(name),
  sqlc.arg(mime_type), sqlc.arg(size), sqlc.arg(checksum),
  sqlc.arg(storage_id), sqlc.arg(storage_key), sqlc.arg(url),
  sqlc.arg(version), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: GetFile :one
SELECT * FROM files WHERE id = sqlc.arg(id);

-- name: RenameFile :execrows
UPDATE files SET
  name       = sqlc.arg(name),
  updated_at = sqlc.arg(updated_at),
  version    = version + 1
WHERE id = sqlc.arg(id) AND deleting_at IS NULL;

-- name: TombstoneFile :execrows
UPDATE files SET
  deleting_at = sqlc.arg(deleting_at),
  purge_at    = sqlc.arg(purge_at),
  updated_at  = sqlc.arg(updated_at),
  version     = version + 1
WHERE id = sqlc.arg(id) AND deleting_at IS NULL;

-- name: ListPurgeCandidates :many
SELECT id, storage_id, storage_key
FROM files
WHERE purge_at IS NOT NULL
  AND purge_at <= sqlc.arg(due)
  AND deleting_at IS NOT NULL
  AND (gc_lease_until IS NULL OR gc_lease_until <= sqlc.arg(due))
ORDER BY purge_at
LIMIT sqlc.arg(page_size);

-- name: LeaseFile :execrows
UPDATE files SET gc_lease_until = sqlc.arg(gc_lease_until)
WHERE id = sqlc.arg(id) AND deleting_at IS NOT NULL;

-- name: DeleteFile :execrows
DELETE FROM files
WHERE id = sqlc.arg(id)
  AND deleting_at IS NOT NULL
  AND gc_lease_until = sqlc.arg(gc_lease_until);

-- name: DeleteFileNow :execrows
DELETE FROM files WHERE id = sqlc.arg(id);

-- name: ListFilesDesc :many
SELECT files.* FROM files
JOIN file_owners fo ON fo.file_id = files.id
WHERE (sqlc.arg('all') = 1
    OR files.uploader_id = sqlc.narg('viewer_id')
    OR fo.owner_kind IN ('avatar', 'system'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL
    OR (CAST(sqlc.narg('status') AS TEXT) = 'deleting' AND deleting_at IS NOT NULL)
    OR (CAST(sqlc.narg('status') AS TEXT) = 'active' AND deleting_at IS NULL))
  AND (CAST(sqlc.narg('status') AS TEXT) = 'deleting' OR deleting_at IS NULL)
  AND (CAST(sqlc.narg('storage_id') AS TEXT) IS NULL OR storage_id = CAST(sqlc.narg('storage_id') AS TEXT))
  AND (CAST(sqlc.narg('uploader_id') AS TEXT) IS NULL OR uploader_id = CAST(sqlc.narg('uploader_id') AS TEXT))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL
    OR instr(lower(name), lower(CAST(sqlc.narg('search') AS TEXT))) > 0)
  AND (CAST(sqlc.narg('after_sort') AS INTEGER) IS NULL
    OR created_at < CAST(sqlc.narg('after_sort') AS INTEGER)
    OR (created_at = CAST(sqlc.narg('after_sort') AS INTEGER)
      AND id < CAST(sqlc.narg('after_id') AS TEXT)))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit');
