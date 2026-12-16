-- name: CreateEcho :exec
INSERT INTO echoes (
  id, author_id, kind, title, content, status, published_at,
  layout, visibility, version, created_at, updated_at
) VALUES (
  sqlc.arg(id), sqlc.arg(author_id), sqlc.arg(kind), sqlc.arg(title),
  sqlc.arg(content), sqlc.arg(status), sqlc.narg(published_at),
  sqlc.arg(layout), sqlc.arg(visibility), sqlc.arg(version),
  sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: CreateEchoFile :exec
INSERT INTO echo_files (echo_id, file_id, position, is_cover)
VALUES (sqlc.arg(echo_id), sqlc.arg(file_id), sqlc.arg(position), sqlc.arg(is_cover));

-- name: CreateEchoTag :exec
INSERT INTO echo_tags (echo_id, tag_id)
VALUES (sqlc.arg(echo_id), sqlc.arg(tag_id));

-- name: CreateEchoExtension :exec
INSERT INTO echo_extensions (echo_id, type, schema_version, payload, created_at, updated_at)
VALUES (
  sqlc.arg(echo_id), sqlc.arg(type), sqlc.arg(schema_version),
  sqlc.arg(payload), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: GetEcho :one
SELECT * FROM echoes WHERE id = sqlc.arg(id);

-- GetEchoAccess returns the three fields file authorization needs. A draft is
-- never publicly readable, whatever its visibility says.
-- name: GetEchoAccess :one
SELECT id, author_id, visibility, status FROM echoes WHERE id = sqlc.arg(id);

-- name: GetEchoVersion :one
SELECT version FROM echoes WHERE id = sqlc.arg(id);

-- name: ListEchoFileLinks :many
SELECT file_id, position, is_cover FROM echo_files
WHERE echo_id = sqlc.arg(echo_id)
ORDER BY position ASC;

-- name: ListEchoFiles :many
SELECT echo_id, file_id, position, is_cover FROM echo_files
WHERE echo_id IN (sqlc.slice(echo_ids))
ORDER BY echo_id ASC, position ASC;

-- name: ListEchoTags :many
SELECT echo_id, tag_id FROM echo_tags
WHERE echo_id IN (sqlc.slice(echo_ids))
ORDER BY echo_id ASC, tag_id ASC;

-- name: ListEchoExtensions :many
SELECT echo_id, type, schema_version, payload FROM echo_extensions
WHERE echo_id IN (sqlc.slice(echo_ids));

-- Published pages are the public timeline, ordered by publication time. The
-- kind filter is optional; the draft query below never sees published rows.
-- name: ListPublishedEchoesPageAsc :many
SELECT * FROM echoes
WHERE status = 'published'
  AND (visibility = 'public'
    OR (visibility = 'protected' AND CAST(sqlc.narg(viewer) AS TEXT) IS NOT NULL)
    OR (visibility = 'private' AND author_id = CAST(sqlc.narg(viewer) AS TEXT)))
  AND (CAST(sqlc.narg(kind) AS TEXT) IS NULL
    OR echoes.kind = CAST(sqlc.narg(kind) AS TEXT))
  AND (CAST(sqlc.narg(visibility) AS TEXT) IS NULL
    OR echoes.visibility = CAST(sqlc.narg(visibility) AS TEXT))
  AND (CAST(sqlc.narg(author_id) AS TEXT) IS NULL
    OR echoes.author_id = CAST(sqlc.narg(author_id) AS TEXT))
  AND (CAST(sqlc.narg(search) AS TEXT) IS NULL
    OR instr(lower(content), lower(CAST(sqlc.narg(search) AS TEXT))) > 0
    OR instr(lower(title), lower(CAST(sqlc.narg(search) AS TEXT))) > 0)
  AND (CAST(sqlc.narg(tag_json) AS TEXT) IS NULL
    OR EXISTS (
      SELECT 1 FROM echo_tags et
      WHERE et.echo_id = echoes.id
        AND et.tag_id IN (SELECT value FROM json_each(CAST(sqlc.narg(tag_json) AS TEXT)))))
  AND (CAST(sqlc.narg(from_time) AS INTEGER) IS NULL
    OR published_at >= CAST(sqlc.narg(from_time) AS INTEGER))
  AND (CAST(sqlc.narg(to_time) AS INTEGER) IS NULL
    OR published_at <= CAST(sqlc.narg(to_time) AS INTEGER))
  AND (CAST(sqlc.narg(after_published_at) AS INTEGER) IS NULL
    OR published_at > CAST(sqlc.narg(after_published_at) AS INTEGER)
    OR (published_at = CAST(sqlc.narg(after_published_at) AS INTEGER)
      AND id > CAST(sqlc.narg(after_id) AS TEXT)))
ORDER BY published_at ASC, id ASC
LIMIT sqlc.arg(limit);

-- name: ListPublishedEchoesPageDesc :many
SELECT * FROM echoes
WHERE status = 'published'
  AND (visibility = 'public'
    OR (visibility = 'protected' AND CAST(sqlc.narg(viewer) AS TEXT) IS NOT NULL)
    OR (visibility = 'private' AND author_id = CAST(sqlc.narg(viewer) AS TEXT)))
  AND (CAST(sqlc.narg(kind) AS TEXT) IS NULL
    OR echoes.kind = CAST(sqlc.narg(kind) AS TEXT))
  AND (CAST(sqlc.narg(visibility) AS TEXT) IS NULL
    OR echoes.visibility = CAST(sqlc.narg(visibility) AS TEXT))
  AND (CAST(sqlc.narg(author_id) AS TEXT) IS NULL
    OR echoes.author_id = CAST(sqlc.narg(author_id) AS TEXT))
  AND (CAST(sqlc.narg(search) AS TEXT) IS NULL
    OR instr(lower(content), lower(CAST(sqlc.narg(search) AS TEXT))) > 0
    OR instr(lower(title), lower(CAST(sqlc.narg(search) AS TEXT))) > 0)
  AND (CAST(sqlc.narg(tag_json) AS TEXT) IS NULL
    OR EXISTS (
      SELECT 1 FROM echo_tags et
      WHERE et.echo_id = echoes.id
        AND et.tag_id IN (SELECT value FROM json_each(CAST(sqlc.narg(tag_json) AS TEXT)))))
  AND (CAST(sqlc.narg(from_time) AS INTEGER) IS NULL
    OR published_at >= CAST(sqlc.narg(from_time) AS INTEGER))
  AND (CAST(sqlc.narg(to_time) AS INTEGER) IS NULL
    OR published_at <= CAST(sqlc.narg(to_time) AS INTEGER))
  AND (CAST(sqlc.narg(after_published_at) AS INTEGER) IS NULL
    OR published_at < CAST(sqlc.narg(after_published_at) AS INTEGER)
    OR (published_at = CAST(sqlc.narg(after_published_at) AS INTEGER)
      AND id < CAST(sqlc.narg(after_id) AS TEXT)))
ORDER BY published_at DESC, id DESC
LIMIT sqlc.arg(limit);

-- Draft pages are author-only and ordered by last edit. The service pins kind
-- and status; no visibility widening exists on this path.
-- name: ListDraftEchoesPage :many
SELECT * FROM echoes
WHERE author_id = sqlc.arg(author_id)
  AND status = 'draft'
  AND kind = 'article'
  AND (CAST(sqlc.narg(search) AS TEXT) IS NULL
    OR instr(lower(content), lower(CAST(sqlc.narg(search) AS TEXT))) > 0
    OR instr(lower(title), lower(CAST(sqlc.narg(search) AS TEXT))) > 0)
  AND (CAST(sqlc.narg(tag_json) AS TEXT) IS NULL
    OR EXISTS (
      SELECT 1 FROM echo_tags et
      WHERE et.echo_id = echoes.id
        AND et.tag_id IN (SELECT value FROM json_each(CAST(sqlc.narg(tag_json) AS TEXT)))))
  AND (CAST(sqlc.narg(from_time) AS INTEGER) IS NULL
    OR updated_at >= CAST(sqlc.narg(from_time) AS INTEGER))
  AND (CAST(sqlc.narg(to_time) AS INTEGER) IS NULL
    OR updated_at <= CAST(sqlc.narg(to_time) AS INTEGER))
  AND (CAST(sqlc.narg(after_updated_at) AS INTEGER) IS NULL
    OR updated_at < CAST(sqlc.narg(after_updated_at) AS INTEGER)
    OR (updated_at = CAST(sqlc.narg(after_updated_at) AS INTEGER)
      AND id < CAST(sqlc.narg(after_id) AS TEXT)))
ORDER BY updated_at DESC, id DESC
LIMIT sqlc.arg(limit);

-- name: RandomEcho :one
SELECT * FROM echoes
WHERE status = 'published'
  AND (visibility = 'public'
    OR (visibility = 'protected' AND CAST(sqlc.narg(viewer) AS TEXT) IS NOT NULL)
    OR (visibility = 'private' AND author_id = CAST(sqlc.narg(viewer) AS TEXT)))
ORDER BY RANDOM()
LIMIT 1;

-- name: ListPublicEchoRefs :many
SELECT id, kind, updated_at FROM echoes
WHERE visibility = 'public' AND status = 'published'
ORDER BY updated_at DESC, id DESC
LIMIT sqlc.arg(limit) OFFSET sqlc.arg(offset);

-- name: GetPublicEchoStats :one
SELECT COUNT(*) AS count, CAST(COALESCE(MAX(updated_at), 0) AS INTEGER) AS updated_at
FROM echoes
WHERE visibility = 'public' AND status = 'published';

-- name: CountEchoFiles :one
SELECT COUNT(*) FROM echo_files WHERE echo_id = sqlc.arg(echo_id);

-- UpdateEcho rewrites the fields an edit may change. kind, status and
-- published_at are lifecycle columns and are deliberately absent.
-- name: UpdateEcho :execrows
UPDATE echoes SET
  title      = sqlc.arg(title),
  content    = sqlc.arg(content),
  layout     = sqlc.arg(layout),
  visibility = sqlc.arg(visibility),
  updated_at = sqlc.arg(now),
  version    = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(expected_version);

-- name: PublishEcho :execrows
UPDATE echoes SET
  status       = 'published',
  published_at = sqlc.arg(published_at),
  updated_at   = sqlc.arg(now),
  version      = version + 1
WHERE id = sqlc.arg(id) AND status = 'draft';

-- name: UnpublishEcho :execrows
UPDATE echoes SET
  status       = 'draft',
  published_at = NULL,
  updated_at   = sqlc.arg(now),
  version      = version + 1
WHERE id = sqlc.arg(id) AND status = 'published';

-- name: ClearEchoCover :execrows
UPDATE echo_files SET is_cover = 0
WHERE echo_id = sqlc.arg(echo_id) AND is_cover = 1;

-- name: SetEchoCover :execrows
UPDATE echo_files SET is_cover = 1
WHERE echo_id = sqlc.arg(echo_id) AND file_id = sqlc.arg(file_id);

-- name: IncrementEchoVersion :execrows
UPDATE echoes SET updated_at = sqlc.arg(now), version = version + 1
WHERE id = sqlc.arg(id);

-- name: DeleteEcho :execrows
DELETE FROM echoes WHERE id = sqlc.arg(id);

-- name: DeleteEchoFiles :exec
DELETE FROM echo_files WHERE echo_id = sqlc.arg(echo_id);

-- name: DeleteEchoTags :exec
DELETE FROM echo_tags WHERE echo_id = sqlc.arg(echo_id);

-- name: DeleteEchoExtensions :exec
DELETE FROM echo_extensions WHERE echo_id = sqlc.arg(echo_id);

-- name: DeleteEchoesByAuthor :execrows
DELETE FROM echoes WHERE author_id = sqlc.arg(author_id);
