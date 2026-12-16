-- name: CreateLike :execrows
INSERT OR IGNORE INTO echo_likes (echo_id, user_id, visitor_key, created_at)
VALUES (
  sqlc.arg(echo_id),
  CAST(sqlc.narg(user_id) AS TEXT), CAST(sqlc.narg(visitor_key) AS TEXT),
  sqlc.arg(created_at)
);

-- name: DeleteLike :execrows
DELETE FROM echo_likes
WHERE echo_id = sqlc.arg(echo_id)
  AND (user_id = CAST(sqlc.narg(user_id) AS TEXT)
       OR visitor_key = CAST(sqlc.narg(visitor_key) AS TEXT));

-- name: ListLikeCounts :many
SELECT echo_id, COUNT(*) AS count,
  MAX(CASE WHEN user_id = CAST(sqlc.narg(viewer_user_id) AS TEXT)
             OR visitor_key = CAST(sqlc.narg(viewer_visitor_key) AS TEXT)
           THEN 1 ELSE 0 END) AS liked
FROM echo_likes
WHERE echo_id IN (sqlc.slice(echo_ids))
GROUP BY echo_id;

-- name: ListLikeActors :many
SELECT COALESCE(user_id, '') AS user_id, created_at
FROM echo_likes
WHERE echo_id = sqlc.arg(echo_id)
  AND user_id IS NOT NULL
  AND (CAST(sqlc.narg(after_created_at) AS INTEGER) IS NULL
       OR created_at < CAST(sqlc.narg(after_created_at) AS INTEGER)
       OR (created_at = CAST(sqlc.narg(after_created_at) AS INTEGER)
           AND user_id < CAST(sqlc.narg(after_id) AS TEXT)))
ORDER BY created_at DESC, user_id DESC
LIMIT sqlc.arg(limit);

-- name: CountVisitorLikes :one
SELECT COUNT(*)
FROM echo_likes
WHERE echo_id = sqlc.arg(echo_id)
  AND visitor_key IS NOT NULL;
