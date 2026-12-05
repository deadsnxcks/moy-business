-- name: FindRouteByID :one
SELECT id, position_id, title, description
FROM routes
WHERE id = $1;

-- name: ListModulesByRoute :many
SELECT m.id, m.route_id, m.code, m.title, m.description, m.sort_order,
       m.is_pre_onboarding, m.requires_quiz,
       (SELECT count(*) FROM lessons l WHERE l.module_id = m.id AND l.deleted_at IS NULL) AS lesson_count,
       q.id AS quiz_id
FROM modules m
LEFT JOIN quizzes q ON q.module_id = m.id
WHERE m.route_id = $1
ORDER BY m.sort_order;

-- name: ListModuleProgressByEnrollment :many
SELECT id, enrollment_id, module_id, cycle_number, started_at, completed_at, completed_step_count
FROM module_progress
WHERE enrollment_id = $1
ORDER BY module_id, cycle_number;

-- name: ListLessonProgressByEnrollment :many
SELECT lp.module_progress_id, lp.lesson_id, lp.completed_at
FROM lesson_progress lp
JOIN module_progress mp ON mp.id = lp.module_progress_id
WHERE mp.enrollment_id = $1;

-- name: ListAcknowledgementsByEnrollment :many
SELECT da.module_progress_id, da.lesson_id, da.document_version, da.acknowledged_at
FROM document_acknowledgements da
JOIN module_progress mp ON mp.id = da.module_progress_id
WHERE mp.enrollment_id = $1;

-- name: ListAttemptsByEnrollment :many
SELECT qa.module_progress_id, qa.quiz_id,
       COALESCE(qa.score, 0)::float8 AS score,
       COALESCE(qa.is_passed, false) AS is_passed,
       qa.completed_at
FROM quiz_attempts qa
JOIN module_progress mp ON mp.id = qa.module_progress_id
WHERE mp.enrollment_id = $1 AND qa.status = 'COMPLETED';

-- name: FindCurrentModuleProgress :one
SELECT id, enrollment_id, module_id, cycle_number, started_at, completed_at, completed_step_count
FROM module_progress
WHERE enrollment_id = $1 AND module_id = $2
ORDER BY cycle_number DESC
LIMIT 1;

-- name: CreateModuleProgress :one
INSERT INTO module_progress (enrollment_id, module_id, cycle_number, started_at)
VALUES ($1, $2, 1, now())
ON CONFLICT (enrollment_id, module_id, cycle_number)
DO UPDATE SET started_at = COALESCE(module_progress.started_at, now())
RETURNING id, enrollment_id, module_id, cycle_number, started_at, completed_at, completed_step_count;

-- name: CompleteLessonStep :exec
INSERT INTO lesson_progress (module_progress_id, lesson_id, completed_at)
VALUES ($1, $2, now())
ON CONFLICT (module_progress_id, lesson_id) DO NOTHING;

-- name: AcknowledgeDocument :exec
INSERT INTO document_acknowledgements (user_id, module_progress_id, lesson_id, document_version)
VALUES ($1, $2, $3, $4)
ON CONFLICT (module_progress_id, lesson_id, document_version) DO NOTHING;

-- name: CountCompletedLessons :one
SELECT count(*)
FROM lesson_progress
WHERE module_progress_id = $1;

-- name: IsQuizPassed :one
SELECT EXISTS (
    SELECT 1
    FROM quiz_attempts
    WHERE module_progress_id = $1
      AND quiz_id = $2
      AND status = 'COMPLETED'
      AND is_passed
);

-- name: CompleteModuleProgress :exec
UPDATE module_progress
SET completed_at = now(), completed_step_count = $2
WHERE id = $1 AND completed_at IS NULL;

-- name: AreAllModulesCompleted :one
SELECT NOT EXISTS (
    SELECT 1
    FROM modules m
    WHERE m.route_id = $1
      AND NOT EXISTS (
          SELECT 1
          FROM module_progress mp
          WHERE mp.enrollment_id = $2
            AND mp.module_id = m.id
            AND mp.cycle_number = (
                SELECT max(cycle_number)
                FROM module_progress
                WHERE enrollment_id = $2 AND module_id = m.id
            )
            AND mp.completed_at IS NOT NULL
      )
);

-- name: UpdateEnrollmentStatus :exec
UPDATE enrollments
SET status = $2,
    completed_at = CASE WHEN $2 = 'COMPLETED' THEN now() ELSE completed_at END
WHERE id = $1;

-- name: FindActiveInvitationByUserID :one
SELECT id, user_id, expires_at, used_at, created_at
FROM invitations
WHERE user_id = $1 AND used_at IS NULL
ORDER BY created_at DESC
LIMIT 1;

-- name: MarkInvitationUsed :exec
UPDATE invitations
SET used_at = now()
WHERE id = $1 AND used_at IS NULL;

-- name: RevokePreSessions :exec
UPDATE sessions
SET revoked_at = now()
WHERE user_id = $1 AND revoked_at IS NULL AND scope = 'PRE_ONBOARDING';

-- name: SetUserCredentials :exec
UPDATE users
SET email = $2, password_hash = $3, updated_at = now()
WHERE id = $1;

-- name: EmailExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE lower(email) = lower($1));
