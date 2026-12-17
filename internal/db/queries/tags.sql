-- name: CreateTag :exec
INSERT INTO tags (id, name, slug, version, created_at, updated_at)
VALUES (
  sqlc.arg(id), sqlc.arg(name), sqlc.arg(slug), sqlc.arg(version),
  sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: GetTag :one
SELECT id, name, slug, version, created_at, updated_at
FROM tags WHERE id = sqlc.arg(id);

-- name: GetTagByName :one
SELECT id, name, slug, version, created_at, updated_at
FROM tags WHERE lower(name) = lower(sqlc.arg(name));

-- name: GetTagsByIDs :many
SELECT id, name, slug, version, created_at, updated_at
FROM tags WHERE id IN (sqlc.slice(ids));

-- name: ListTags :many
SELECT t.id, t.name, t.slug, t.version, t.created_at, t.updated_at, COUNT(e.id) AS usage_count
FROM tags t
LEFT JOIN echo_tags et ON et.tag_id = t.id
LEFT JOIN echoes e ON e.id = et.echo_id
  AND e.status = 'published'
  AND (e.visibility = 'public'
    OR (e.visibility = 'protected' AND CAST(sqlc.narg(viewer) AS TEXT) IS NOT NULL)
    OR (e.visibility = 'private' AND e.author_id = CAST(sqlc.narg(viewer) AS TEXT)))
GROUP BY t.id
ORDER BY COUNT(e.id) DESC, lower(t.name) ASC, t.id ASC;

-- name: ListTagUsage :many
SELECT t.id, COUNT(e.id) AS usage_count
FROM tags t
LEFT JOIN echo_tags et ON et.tag_id = t.id
LEFT JOIN echoes e ON e.id = et.echo_id
  AND e.status = 'published'
  AND (e.visibility = 'public'
    OR (e.visibility = 'protected' AND CAST(sqlc.narg(viewer) AS TEXT) IS NOT NULL)
    OR (e.visibility = 'private' AND e.author_id = CAST(sqlc.narg(viewer) AS TEXT)))
GROUP BY t.id;

-- name: DeleteTag :execrows
DELETE FROM tags WHERE id = sqlc.arg(id);
