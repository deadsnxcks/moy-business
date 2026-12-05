-- name: AbandonActiveAttempts :exec
UPDATE quiz_attempts
SET status = 'ABANDONED', completed_at = now()
WHERE module_progress_id = $1 AND quiz_id = $2 AND status = 'IN_PROGRESS';

-- name: CreateQuizAttempt :one
INSERT INTO quiz_attempts (module_progress_id, quiz_id, status, snapshot, answers, passing_score, total_questions)
VALUES ($1, $2, 'IN_PROGRESS', $3, '{}'::jsonb, $4, $5)
RETURNING id, module_progress_id, quiz_id, status, snapshot, answers,
          passing_score, total_questions,
          COALESCE(correct_answers, 0) AS correct_answers,
          COALESCE(score, 0)::float8 AS score,
          COALESCE(is_passed, false) AS is_passed,
          started_at, completed_at;

-- name: FindAttemptForUser :one
SELECT qa.id, qa.module_progress_id, qa.quiz_id, qa.status, qa.snapshot, qa.answers,
       qa.passing_score, qa.total_questions,
       COALESCE(qa.correct_answers, 0) AS correct_answers,
       COALESCE(qa.score, 0)::float8 AS score,
       COALESCE(qa.is_passed, false) AS is_passed,
       qa.started_at, qa.completed_at
FROM quiz_attempts qa
JOIN module_progress mp ON mp.id = qa.module_progress_id
JOIN enrollments e ON e.id = mp.enrollment_id
WHERE qa.id = $1 AND e.user_id = $2;

-- name: UpdateAttemptAnswers :exec
UPDATE quiz_attempts
SET answers = $2
WHERE id = $1 AND status = 'IN_PROGRESS';

-- name: CompleteAttempt :exec
UPDATE quiz_attempts
SET status = 'COMPLETED',
    correct_answers = $2,
    score = $3::float8,
    is_passed = $4,
    completed_at = now()
WHERE id = $1 AND status = 'IN_PROGRESS';
