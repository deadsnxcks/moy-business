-- name: ListReadyMaterialsForUser :many
SELECT l.id, l.version
FROM lessons l
JOIN modules m ON m.id = l.module_id
JOIN enrollments e ON e.route_id = m.route_id
WHERE e.id = $1
  AND l.deleted_at IS NULL
  AND l.index_status = 'READY'
  AND (sqlc.arg(full_access)::boolean OR m.is_pre_onboarding)
ORDER BY m.sort_order, l.sort_order;

-- name: ListRecentMessages :many
SELECT id, user_id, role, content, sources, created_at
FROM messages
WHERE user_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2;

-- name: CreateMessage :one
INSERT INTO messages (user_id, role, content, sources, created_at)
VALUES ($1, $2, $3, $4, clock_timestamp())
RETURNING id, user_id, role, content, sources, created_at;
