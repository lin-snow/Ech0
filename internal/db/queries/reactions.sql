-- name: CreateReaction :exec
INSERT OR IGNORE INTO reactions (echo_id, type, user_id, visitor_key, created_at)
VALUES (
  sqlc.arg(echo_id), sqlc.arg(type),
  CAST(sqlc.narg(user_id) AS TEXT), CAST(sqlc.narg(visitor_key) AS TEXT),
  sqlc.arg(created_at)
);

-- name: ListReactionCounts :many
SELECT echo_id, type, COUNT(*) AS count,
  MAX(CASE WHEN user_id = CAST(sqlc.narg(viewer_user_id) AS TEXT)
             OR visitor_key = CAST(sqlc.narg(viewer_visitor_key) AS TEXT)
           THEN 1 ELSE 0 END) AS reacted
FROM reactions
WHERE echo_id IN (sqlc.slice(echo_ids))
GROUP BY echo_id, type;

-- name: DeleteReaction :exec
DELETE FROM reactions
WHERE echo_id = sqlc.arg(echo_id)
  AND type = sqlc.arg(type)
  AND (user_id = CAST(sqlc.narg(user_id) AS TEXT)
       OR visitor_key = CAST(sqlc.narg(visitor_key) AS TEXT));
