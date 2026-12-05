-- name: FindUserByEmail :one
SELECT u.id, u.first_name, u.last_name, u.patronymic, u.role,
       u.position_id, p.name AS position_name,
       u.email, u.password_hash, u.created_at, u.updated_at
FROM users u
LEFT JOIN positions p ON p.id = u.position_id
WHERE lower(u.email) = lower($1) AND u.deleted_at IS NULL;

-- name: FindUserByID :one
SELECT u.id, u.first_name, u.last_name, u.patronymic, u.role,
       u.position_id, p.name AS position_name,
       u.email, u.password_hash, u.created_at, u.updated_at
FROM users u
LEFT JOIN positions p ON p.id = u.position_id
WHERE u.id = $1 AND u.deleted_at IS NULL;

-- name: CreateSession :one
INSERT INTO sessions (user_id, scope, invitation_id, token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, user_id, scope, invitation_id, expires_at, revoked_at, created_at;

-- name: FindSessionByTokenHash :one
SELECT id, user_id, scope, invitation_id, expires_at, revoked_at, created_at
FROM sessions
WHERE token_hash = $1;

-- name: RevokeSession :exec
UPDATE sessions
SET revoked_at = now()
WHERE id = $1 AND revoked_at IS NULL;

-- name: FindInvitationByTokenHash :one
SELECT id, user_id, expires_at, used_at, created_at
FROM invitations
WHERE token_hash = $1;

-- name: FindActiveEnrollmentByUserID :one
SELECT id, user_id, route_id, status, started_at, completed_at
FROM enrollments
WHERE user_id = $1
ORDER BY started_at DESC
LIMIT 1;
