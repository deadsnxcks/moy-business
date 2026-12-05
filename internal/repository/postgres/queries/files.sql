-- name: CreateFile :one
INSERT INTO files (storage_key, original_name, mime_type, size_bytes, sha256)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, storage_key, original_name, mime_type, size_bytes, sha256, created_at;

-- name: FindFileByID :one
SELECT id, storage_key, original_name, mime_type, size_bytes, sha256, created_at
FROM files
WHERE id = $1;

-- name: CanEmployeeAccessFile :one
SELECT EXISTS (
    SELECT 1
    FROM lessons l
    JOIN modules m ON m.id = l.module_id
    JOIN enrollments e ON e.route_id = m.route_id
    WHERE l.file_id = $1
      AND l.deleted_at IS NULL
      AND e.user_id = $2
      AND e.completed_at IS NULL
      AND (sqlc.arg(full_access)::boolean OR m.is_pre_onboarding)

    UNION ALL

    SELECT 1
    FROM lesson_images li
    JOIN lessons l ON l.id = li.lesson_id
    JOIN modules m ON m.id = l.module_id
    JOIN enrollments e ON e.route_id = m.route_id
    WHERE li.file_id = $1
      AND l.deleted_at IS NULL
      AND e.user_id = $2
      AND e.completed_at IS NULL
      AND (sqlc.arg(full_access)::boolean OR m.is_pre_onboarding)
);
