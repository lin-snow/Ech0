-- name: CreateComment :exec
INSERT INTO comments (
  id, echo_id, parent_id, author_id, author_name, author_email,
  author_website, content, status, source, pinned, ip_hash, user_agent,
  created_at, updated_at, version
) VALUES (
  sqlc.arg(id), sqlc.arg(echo_id), sqlc.narg(parent_id), sqlc.narg(author_id),
  sqlc.arg(author_name), sqlc.arg(author_email), sqlc.arg(author_website),
  sqlc.arg(content), sqlc.arg(status), sqlc.arg(source), sqlc.arg(pinned),
  sqlc.arg(ip_hash), sqlc.arg(user_agent), sqlc.arg(created_at),
  sqlc.arg(updated_at), sqlc.arg(version)
);

-- name: GetComment :one
SELECT * FROM comments WHERE id = sqlc.arg(id);

-- name: GetCommentVersion :one
SELECT version FROM comments
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: GetComments :many
SELECT c.* FROM comments c
JOIN echoes e ON e.id = c.echo_id
WHERE c.deleted_at IS NULL
  AND e.status = 'published'
  AND (e.visibility = 'public'
    OR (e.visibility = 'protected' AND CAST(sqlc.narg(viewer) AS TEXT) IS NOT NULL)
    OR (e.visibility = 'private' AND e.author_id = CAST(sqlc.narg(viewer) AS TEXT)))
  AND c.id IN (sqlc.slice(ids));

-- name: GetCommentThread :many
SELECT * FROM comments
WHERE echo_id = sqlc.arg(echo_id)
ORDER BY created_at ASC, id ASC;

-- name: ListCommentsPageAsc :many
SELECT c.* FROM comments c
JOIN echoes e ON e.id = c.echo_id
WHERE e.status = 'published'
  AND (e.visibility = 'public'
    OR (e.visibility = 'protected' AND CAST(sqlc.narg(viewer) AS TEXT) IS NOT NULL)
    OR (e.visibility = 'private' AND e.author_id = CAST(sqlc.narg(viewer) AS TEXT)))
  AND c.deleted_at IS NULL
  AND (CAST(sqlc.narg(echo_id) AS TEXT) IS NULL OR c.echo_id = CAST(sqlc.narg(echo_id) AS TEXT))
  AND (CAST(sqlc.narg(status) AS TEXT) IS NULL OR c.status = CAST(sqlc.narg(status) AS TEXT))
  AND (CAST(sqlc.narg(pinned) AS INTEGER) IS NULL OR c.pinned = CAST(sqlc.narg(pinned) AS INTEGER))
  AND (CAST(sqlc.narg(search) AS TEXT) IS NULL
    OR instr(lower(c.content), lower(CAST(sqlc.narg(search) AS TEXT))) > 0
    OR instr(lower(c.author_name), lower(CAST(sqlc.narg(search) AS TEXT))) > 0
    OR instr(lower(c.author_email), lower(CAST(sqlc.narg(search) AS TEXT))) > 0)
  AND (CAST(sqlc.narg(after_created_at) AS INTEGER) IS NULL
    OR c.created_at > CAST(sqlc.narg(after_created_at) AS INTEGER)
    OR (c.created_at = CAST(sqlc.narg(after_created_at) AS INTEGER)
      AND c.id > CAST(sqlc.narg(after_id) AS TEXT)))
ORDER BY c.created_at ASC, c.id ASC
LIMIT sqlc.arg(limit);

-- name: ListCommentsPageDesc :many
SELECT c.* FROM comments c
JOIN echoes e ON e.id = c.echo_id
WHERE e.status = 'published'
  AND (e.visibility = 'public'
    OR (e.visibility = 'protected' AND CAST(sqlc.narg(viewer) AS TEXT) IS NOT NULL)
    OR (e.visibility = 'private' AND e.author_id = CAST(sqlc.narg(viewer) AS TEXT)))
  AND c.deleted_at IS NULL
  AND (CAST(sqlc.narg(echo_id) AS TEXT) IS NULL OR c.echo_id = CAST(sqlc.narg(echo_id) AS TEXT))
  AND (CAST(sqlc.narg(status) AS TEXT) IS NULL OR c.status = CAST(sqlc.narg(status) AS TEXT))
  AND (CAST(sqlc.narg(pinned) AS INTEGER) IS NULL OR c.pinned = CAST(sqlc.narg(pinned) AS INTEGER))
  AND (CAST(sqlc.narg(search) AS TEXT) IS NULL
    OR instr(lower(c.content), lower(CAST(sqlc.narg(search) AS TEXT))) > 0
    OR instr(lower(c.author_name), lower(CAST(sqlc.narg(search) AS TEXT))) > 0
    OR instr(lower(c.author_email), lower(CAST(sqlc.narg(search) AS TEXT))) > 0)
  AND (CAST(sqlc.narg(after_created_at) AS INTEGER) IS NULL
    OR c.created_at < CAST(sqlc.narg(after_created_at) AS INTEGER)
    OR (c.created_at = CAST(sqlc.narg(after_created_at) AS INTEGER)
      AND c.id < CAST(sqlc.narg(after_id) AS TEXT)))
ORDER BY c.created_at DESC, c.id DESC
LIMIT sqlc.arg(limit);

-- name: CountRecentComments :one
SELECT
  (SELECT COUNT(*) FROM comments c
    WHERE c.ip_hash = sqlc.arg(ip_value) AND c.ip_hash <> '' AND c.created_at >= sqlc.arg(since)),
  (SELECT COUNT(*) FROM comments c
    WHERE c.author_email = sqlc.arg(email_value) AND c.author_email <> '' AND c.created_at >= sqlc.arg(since)),
  (SELECT COUNT(*) FROM comments c
    WHERE c.author_id = sqlc.arg(author_value) AND c.created_at >= sqlc.arg(since));

-- name: ListCommentCounts :many
SELECT echo_id, COUNT(*) AS count
FROM comments
WHERE echo_id IN (sqlc.slice(echo_ids))
GROUP BY echo_id;

-- name: ExistsDuplicateComment :one
SELECT EXISTS(
  SELECT 1 FROM comments c
  WHERE c.echo_id = sqlc.arg(echo_value) AND c.content = sqlc.arg(content)
    AND c.created_at >= sqlc.arg(since)
    AND ((sqlc.arg(ip_value) <> '' AND c.ip_hash = sqlc.arg(ip_value))
      OR (sqlc.arg(email_value) <> '' AND c.author_email = sqlc.arg(email_value))
      OR (sqlc.arg(author_value) <> '' AND c.author_id = sqlc.arg(author_value)))
);

-- name: UpdateCommentStatus :execrows
UPDATE comments SET status = sqlc.arg(status), updated_at = sqlc.arg(now), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
  AND (CAST(sqlc.narg(expected_version) AS INTEGER) IS NULL
    OR version = CAST(sqlc.narg(expected_version) AS INTEGER));

-- name: UpdateCommentPinned :execrows
UPDATE comments SET pinned = sqlc.arg(pinned), updated_at = sqlc.arg(now), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
  AND (CAST(sqlc.narg(expected_version) AS INTEGER) IS NULL
    OR version = CAST(sqlc.narg(expected_version) AS INTEGER));

-- name: SoftDeleteComment :execrows
UPDATE comments SET deleted_at = sqlc.arg(now), updated_at = sqlc.arg(now), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
  AND (CAST(sqlc.narg(expected_version) AS INTEGER) IS NULL
    OR version = CAST(sqlc.narg(expected_version) AS INTEGER));

-- Anonymizes a purged user's comments on other authors' Echoes. The row stays
-- as a tombstone so replies keep their parent, but every identity and content
-- column is scrubbed.
-- name: TombstoneCommentsByAuthor :execrows
UPDATE comments SET
  author_id      = NULL,
  author_name    = '',
  author_email   = '',
  author_website = '',
  content        = '',
  ip_hash        = '',
  user_agent     = '',
  pinned         = 0,
  deleted_at     = COALESCE(deleted_at, sqlc.arg(now)),
  updated_at     = sqlc.arg(now),
  version        = version + 1
WHERE author_id = sqlc.arg(author_id);
