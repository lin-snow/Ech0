-- name: CreateFile :exec
INSERT INTO files (
  id, uploader_id, owner_kind, owner_id, owner_since, kind, name, alt,
  mime_type, size, checksum, storage_id, storage_key, url,
  version, created_at, updated_at
) VALUES (
  sqlc.arg(id), sqlc.arg(uploader_id), sqlc.arg(owner_kind), sqlc.arg(owner_id),
  sqlc.arg(owner_since), sqlc.arg(kind), sqlc.arg(name), sqlc.arg(alt),
  sqlc.arg(mime_type), sqlc.arg(size), sqlc.arg(checksum),
  sqlc.arg(storage_id), sqlc.arg(storage_key), sqlc.arg(url),
  sqlc.arg(version), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: InsertFileMetadataIfAbsent :exec
INSERT INTO file_metadata (file_id, kind, payload, updated_at)
VALUES (sqlc.arg(file_id), sqlc.arg(kind), sqlc.arg(payload), sqlc.arg(updated_at))
ON CONFLICT(file_id) DO NOTHING;

-- name: GetFile :one
SELECT * FROM files WHERE id = sqlc.arg(id);

-- name: GetFileOwner :one
SELECT owner_kind, owner_id, owner_since FROM files WHERE id = sqlc.arg(id);

-- name: GetFileState :one
SELECT owner_kind, owner_id, owner_since, deleting_at FROM files WHERE id = sqlc.arg(id);

-- name: GetFileMetadata :one
SELECT * FROM file_metadata WHERE file_id = sqlc.arg(file_id);

-- name: GetFilesByIDs :many
SELECT * FROM files WHERE id IN (sqlc.slice(ids));

-- name: ListFileMetadata :many
SELECT * FROM file_metadata WHERE file_id IN (sqlc.slice(file_ids));

-- name: ListFilesPage :many
SELECT * FROM files
WHERE (sqlc.arg('all') = 1
    OR uploader_id = sqlc.narg('viewer_id')
    OR owner_kind IN ('avatar', 'system'))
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

-- name: GetAvatarUser :one
SELECT id FROM users WHERE avatar_file_id = sqlc.arg(file_id) ORDER BY id ASC LIMIT 1;

-- name: ListPurgeCandidates :many
SELECT id, storage_id, storage_key FROM files
WHERE purge_at IS NOT NULL
  AND purge_at <= sqlc.arg(due)
  AND deleting_at IS NOT NULL
  AND (gc_lease_until IS NULL OR gc_lease_until <= sqlc.arg(due))
ORDER BY purge_at ASC, id ASC
LIMIT sqlc.arg(page_size);

-- name: UpdateFileName :execrows
UPDATE files SET
  name       = sqlc.arg(name),
  updated_at = sqlc.arg(updated_at),
  version    = version + 1
WHERE id = sqlc.arg(id) AND deleting_at IS NULL;

-- name: UpdateFileAlt :execrows
UPDATE files SET
  alt        = sqlc.arg(alt),
  updated_at = sqlc.arg(updated_at),
  version    = version + 1
WHERE id = sqlc.arg(id) AND deleting_at IS NULL;

-- name: UpsertFileMetadata :exec
INSERT INTO file_metadata (file_id, kind, payload, updated_at)
VALUES (sqlc.arg(file_id), sqlc.arg(kind), sqlc.arg(payload), sqlc.arg(updated_at))
ON CONFLICT(file_id) DO UPDATE SET
  kind       = excluded.kind,
  payload    = excluded.payload,
  updated_at = excluded.updated_at;

-- name: ClaimEchoOwner :execrows
UPDATE files SET
  owner_kind = 'echo',
  owner_id = sqlc.arg(echo_id),
  owner_since = sqlc.arg(now)
WHERE id = sqlc.arg(id)
  AND deleting_at IS NULL
  AND (owner_kind = 'upload' OR (owner_kind = 'echo' AND owner_id = sqlc.arg(echo_id)));

-- name: ReleaseEchoOwner :execrows
UPDATE files SET
  owner_kind = 'upload',
  owner_id = COALESCE(uploader_id, ''),
  owner_since = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND owner_kind = 'echo' AND owner_id = sqlc.arg(echo_id);

-- name: ClaimPublicOwner :execrows
UPDATE files SET
  owner_kind = sqlc.arg(kind),
  owner_id = sqlc.arg(owner_id),
  owner_since = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND owner_kind = 'upload' AND deleting_at IS NULL;

-- name: ReleaseSystemOwners :exec
UPDATE files SET
  owner_kind  = 'upload',
  owner_id    = COALESCE(uploader_id, ''),
  owner_since = sqlc.arg(now)
WHERE owner_kind = 'system'
  AND owner_id = sqlc.arg(owner_id)
  AND id <> sqlc.arg(keep_id);

-- name: AssignAvatarOwner :execrows
UPDATE files SET
  owner_kind = 'avatar',
  owner_id = sqlc.arg(user_id),
  owner_since = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: ReleaseAvatarOwner :execrows
UPDATE files SET
  owner_kind = 'upload',
  owner_id = COALESCE(uploader_id, ''),
  owner_since = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND owner_kind = 'avatar';

-- name: LeaseFile :execrows
UPDATE files SET gc_lease_until = sqlc.arg(gc_lease_until)
WHERE id = sqlc.arg(id) AND deleting_at IS NOT NULL;

-- name: TombstoneFile :execrows
UPDATE files SET
  deleting_at = sqlc.arg(deleting_at),
  purge_at    = sqlc.arg(purge_at),
  updated_at  = sqlc.arg(updated_at),
  version     = version + 1
WHERE id = sqlc.arg(id) AND deleting_at IS NULL
  AND owner_kind = 'upload'
  AND owner_id = COALESCE(uploader_id, '');

-- name: TombstoneEchoFilesByAuthor :execrows
UPDATE files SET
  deleting_at = sqlc.arg(deleting_at),
  purge_at    = sqlc.arg(purge_at),
  updated_at  = sqlc.arg(updated_at),
  version     = version + 1
WHERE deleting_at IS NULL
  AND owner_kind <> 'system'
  AND id IN (
    SELECT ef.file_id
    FROM echo_files ef
    JOIN echoes e ON e.id = ef.echo_id
    WHERE e.author_id = sqlc.arg(author_id)
  );

-- name: TombstoneUserFiles :execrows
UPDATE files SET
  deleting_at = sqlc.arg(deleting_at),
  purge_at    = sqlc.arg(purge_at),
  updated_at  = sqlc.arg(updated_at),
  version     = version + 1
WHERE deleting_at IS NULL
  AND owner_kind IN ('upload', 'echo', 'avatar')
  AND (uploader_id = sqlc.arg(user_id)
    OR (owner_kind = 'avatar' AND owner_id = sqlc.arg(user_id)))
  AND NOT EXISTS (
    SELECT 1 FROM echo_files WHERE echo_files.file_id = files.id
  )
  AND NOT EXISTS (
    SELECT 1 FROM users WHERE users.avatar_file_id = files.id
  )
  AND NOT EXISTS (
    SELECT 1 FROM settings
    WHERE settings.key = 'setting.system'
      AND json_valid(settings.value)
      AND lower(json_extract(settings.value, '$.logoFile'))
          IN (files.id, 'files/' || files.id)
  );

-- A settings group can name a file (the system logo); the settings write and
-- the owner claim are two statements, so the sweep must honor that reference.
-- name: TombstoneOrphanFiles :execrows
UPDATE files SET
  deleting_at = sqlc.arg(deleting_at),
  purge_at    = sqlc.arg(purge_at),
  updated_at  = sqlc.arg(updated_at),
  version     = version + 1
WHERE deleting_at IS NULL
  AND owner_kind NOT IN ('avatar', 'system')
  AND owner_since <= sqlc.arg(orphaned_before)
  AND NOT EXISTS (
    SELECT 1 FROM echo_files WHERE echo_files.file_id = files.id
  )
  AND NOT EXISTS (
    SELECT 1 FROM users WHERE users.avatar_file_id = files.id
  )
  AND NOT EXISTS (
    SELECT 1 FROM settings
    WHERE settings.key = 'setting.system'
      AND json_valid(settings.value)
      AND lower(json_extract(settings.value, '$.logoFile'))
          IN (files.id, 'files/' || files.id)
  );

-- name: DeleteFile :execrows
DELETE FROM files
WHERE id = sqlc.arg(id)
  AND deleting_at IS NOT NULL
  AND gc_lease_until = sqlc.arg(gc_lease_until);

-- name: DeleteFileNow :execrows
DELETE FROM files
WHERE id = sqlc.arg(id)
  AND owner_kind = 'upload'
  AND owner_id = COALESCE(uploader_id, '');
