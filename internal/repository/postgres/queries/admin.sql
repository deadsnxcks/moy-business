-- name: ListAcknowledgementDetails :many
SELECT da.lesson_id, l.title, da.document_version, mp.cycle_number, da.acknowledged_at
FROM document_acknowledgements da
JOIN module_progress mp ON mp.id = da.module_progress_id
JOIN lessons l ON l.id = da.lesson_id
WHERE mp.enrollment_id = $1
ORDER BY da.acknowledged_at;

-- name: ListDecisionsByEnrollment :many
SELECT id, enrollment_id, admin_id, type, module_id, reason, created_at
FROM adaptation_decisions
WHERE enrollment_id = $1
ORDER BY created_at;

-- name: FindLatestReworkDecision :one
SELECT id, enrollment_id, admin_id, type, module_id, reason, created_at
FROM adaptation_decisions
WHERE enrollment_id = $1 AND type = 'REWORK_REQUIRED'
ORDER BY created_at DESC
LIMIT 1;

-- name: CreateDecision :one
INSERT INTO adaptation_decisions (enrollment_id, admin_id, type, module_id, reason)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, enrollment_id, admin_id, type, module_id, reason, created_at;

-- name: CreateReworkCycle :one
INSERT INTO module_progress (enrollment_id, module_id, cycle_number, started_at)
VALUES (
    $1,
    $2,
    COALESCE((SELECT max(cycle_number) FROM module_progress WHERE enrollment_id = $1 AND module_id = $2), 0) + 1,
    now()
)
RETURNING id, cycle_number;

-- name: ListCompletedAttemptsByUser :many
SELECT qa.id, qa.quiz_id, q.title AS quiz_title,
       mp.module_id, m.title AS module_title, mp.cycle_number,
       COALESCE(qa.correct_answers, 0) AS correct_answers,
       COALESCE(qa.score, 0)::float8 AS score,
       COALESCE(qa.is_passed, false) AS is_passed,
       qa.passing_score, qa.total_questions, qa.completed_at,
       qa.snapshot, qa.answers
FROM quiz_attempts qa
JOIN module_progress mp ON mp.id = qa.module_progress_id
JOIN enrollments e ON e.id = mp.enrollment_id
JOIN modules m ON m.id = mp.module_id
JOIN quizzes q ON q.id = qa.quiz_id
WHERE e.user_id = $1 AND qa.status = 'COMPLETED'
ORDER BY qa.completed_at DESC;

-- name: FindModuleInRoute :one
SELECT id, route_id, code, title, is_pre_onboarding
FROM modules
WHERE id = $1 AND route_id = $2;

-- name: SoftDeleteUser :exec
UPDATE users
SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND role = 'EMPLOYEE' AND deleted_at IS NULL;

-- name: RevokeUserSessions :exec
UPDATE sessions
SET revoked_at = now()
WHERE user_id = $1 AND revoked_at IS NULL;

-- name: RevokeUserInvitations :exec
UPDATE invitations
SET used_at = now()
WHERE user_id = $1 AND used_at IS NULL;
