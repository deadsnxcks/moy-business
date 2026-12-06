-- name: ListPositions :many
SELECT id, name
FROM positions
ORDER BY name;

-- name: FindPositionByID :one
SELECT id, name
FROM positions
WHERE id = $1;

-- name: FindRouteByPositionID :one
SELECT id, position_id, title, description
FROM routes
WHERE position_id = $1;

-- name: CreateUser :one
INSERT INTO users (first_name, last_name, patronymic, role, position_id)
VALUES ($1, $2, $3, 'EMPLOYEE', $4)
RETURNING id, first_name, last_name, patronymic, role, position_id, email, password_hash, created_at, updated_at;

-- name: CreateEnrollment :one
INSERT INTO enrollments (user_id, route_id, status)
VALUES ($1, $2, 'PRE_ONBOARDING')
RETURNING id, user_id, route_id, status, started_at, completed_at;

-- name: CreateInvitation :one
INSERT INTO invitations (user_id, token_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING id, user_id, expires_at, used_at, created_at;

-- name: FindUserWithPosition :one
SELECT u.id, u.first_name, u.last_name, u.patronymic, u.role,
       u.position_id, p.name AS position_name,
       u.email, u.password_hash, u.created_at, u.updated_at
FROM users u
LEFT JOIN positions p ON p.id = u.position_id
WHERE u.id = $1 AND u.role = 'EMPLOYEE' AND u.deleted_at IS NULL;

-- name: ListEmployees :many
SELECT u.id, u.first_name, u.last_name, u.patronymic, u.role,
       u.position_id, p.name AS position_name,
       u.email, u.password_hash, u.created_at, u.updated_at,
       e.id AS enrollment_id, e.status AS enrollment_status,
       e.started_at AS enrollment_started_at
FROM users u
JOIN LATERAL (
    SELECT e.id, e.status, e.started_at
    FROM enrollments e
    WHERE e.user_id = u.id
    ORDER BY e.started_at DESC
    LIMIT 1
) e ON true
LEFT JOIN positions p ON p.id = u.position_id
WHERE u.role = 'EMPLOYEE' AND u.deleted_at IS NULL
ORDER BY u.created_at DESC;

-- name: EmployeeProgress :one
WITH route AS (
    SELECT e.route_id
    FROM enrollments e
    WHERE e.id = $1
),
current_cycles AS (
    SELECT mp.id
    FROM module_progress mp
    WHERE mp.enrollment_id = $1
      AND mp.cycle_number = (
          SELECT max(mp2.cycle_number)
          FROM module_progress mp2
          WHERE mp2.enrollment_id = mp.enrollment_id
            AND mp2.module_id = mp.module_id
      )
),
totals AS (
    SELECT
        (SELECT count(*) FROM lessons l
         WHERE l.deleted_at IS NULL
           AND l.module_id IN (SELECT id FROM modules WHERE route_id = (SELECT route_id FROM route)))
        +
        (SELECT count(*) FROM quizzes q
         WHERE q.module_id IN (SELECT id FROM modules WHERE route_id = (SELECT route_id FROM route))) AS total_steps
),
completed AS (
    SELECT
        (SELECT count(*) FROM lesson_progress lp
         WHERE lp.module_progress_id IN (SELECT id FROM current_cycles))
        +
        (SELECT count(DISTINCT qa.quiz_id) FROM quiz_attempts qa
         WHERE qa.module_progress_id IN (SELECT id FROM current_cycles)
           AND qa.status = 'COMPLETED'
           AND qa.is_passed) AS completed_steps
)
SELECT totals.total_steps, completed.completed_steps
FROM totals, completed;
