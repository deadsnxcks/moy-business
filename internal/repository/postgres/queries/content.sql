-- name: ListModules :many
SELECT m.id, m.route_id, m.code, m.title, m.description, m.sort_order,
       m.is_pre_onboarding, m.requires_quiz,
       (SELECT count(*) FROM lessons l WHERE l.module_id = m.id AND l.deleted_at IS NULL) AS lesson_count,
       q.id AS quiz_id
FROM modules m
LEFT JOIN quizzes q ON q.module_id = m.id
ORDER BY m.sort_order;

-- name: FindFirstRouteID :one
SELECT id FROM routes ORDER BY id LIMIT 1;

-- name: NextModuleSortOrder :one
SELECT COALESCE(max(sort_order), -1) + 1
FROM modules
WHERE route_id = $1;

-- name: ModuleCodeExists :one
SELECT EXISTS (
    SELECT 1 FROM modules WHERE route_id = $1 AND code = $2
);

-- name: CreateModule :one
INSERT INTO modules (route_id, code, title, description, sort_order, is_pre_onboarding, requires_quiz)
VALUES ($1, $2, $3, $4, $5, false, $6)
RETURNING id, route_id, code, title, description, sort_order, is_pre_onboarding, requires_quiz;

-- name: UpdateModule :one
UPDATE modules
SET code = $2, title = $3, description = $4, requires_quiz = $5
WHERE id = $1
RETURNING id, route_id, code, title, description, sort_order, is_pre_onboarding, requires_quiz;

-- name: ModuleCodeTaken :one
SELECT EXISTS (
    SELECT 1 FROM modules WHERE route_id = $1 AND code = $2 AND id <> $3
);

-- name: ModuleDependencies :one
SELECT
    (SELECT count(*) FROM lessons l WHERE l.module_id = $1) AS lesson_count,
    (SELECT count(*) FROM quizzes z WHERE z.module_id = $1) AS quiz_count,
    (SELECT count(*) FROM module_progress mp WHERE mp.module_id = $1) AS progress_count,
    (SELECT count(*) FROM adaptation_decisions d WHERE d.module_id = $1) AS decision_count;

-- name: DeleteModule :exec
DELETE FROM modules WHERE id = $1;

-- name: FindModuleByID :one
SELECT m.id, m.route_id, m.code, m.title, m.description, m.sort_order,
       m.is_pre_onboarding, m.requires_quiz,
       (SELECT count(*) FROM lessons l WHERE l.module_id = m.id AND l.deleted_at IS NULL) AS lesson_count,
       q.id AS quiz_id
FROM modules m
LEFT JOIN quizzes q ON q.module_id = m.id
WHERE m.id = $1;

-- name: ListLessonsByModule :many
SELECT id, module_id, title, type, content, file_id, sort_order,
       requires_acknowledgement, version, index_status, index_error, updated_at
FROM lessons
WHERE module_id = $1 AND deleted_at IS NULL
ORDER BY sort_order;

-- name: ListLessonImages :many
SELECT file_id
FROM lesson_images
WHERE lesson_id = $1 AND version = $2
ORDER BY file_id;

-- name: CreateLesson :one
INSERT INTO lessons (module_id, title, type, content, file_id, sort_order, requires_acknowledgement, version)
VALUES ($1, $2, $3, $4, $5, $6, $7, 1)
RETURNING id, module_id, title, type, content, file_id, sort_order,
          requires_acknowledgement, version, index_status, index_error, updated_at;

-- name: UpdateLesson :one
UPDATE lessons
SET title = $2,
    type = $3,
    content = $4,
    file_id = $5,
    requires_acknowledgement = $6,
    version = version + 1,
    index_status = 'PENDING',
    index_error = NULL,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, module_id, title, type, content, file_id, sort_order,
          requires_acknowledgement, version, index_status, index_error, updated_at;

-- name: SoftDeleteLesson :exec
UPDATE lessons
SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- name: FindLessonByID :one
SELECT id, module_id, title, type, content, file_id, sort_order,
       requires_acknowledgement, version, index_status, index_error, updated_at
FROM lessons
WHERE id = $1 AND deleted_at IS NULL;

-- name: NextLessonSortOrder :one
SELECT COALESCE(MAX(sort_order), 0) + 1
FROM lessons
WHERE module_id = $1 AND deleted_at IS NULL;

-- name: ListActiveLessonIDs :many
SELECT id
FROM lessons
WHERE module_id = $1 AND deleted_at IS NULL
ORDER BY sort_order;

-- name: ShiftLessonOrder :exec
UPDATE lessons
SET sort_order = sort_order + 10000
WHERE module_id = $1 AND deleted_at IS NULL;

-- name: SetLessonOrder :exec
UPDATE lessons
SET sort_order = $2
WHERE id = $1;

-- name: CreateLessonVersion :exec
INSERT INTO lesson_versions (lesson_id, version, title, content, file_id)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (lesson_id, version) DO NOTHING;

-- name: DeleteLessonImages :exec
DELETE FROM lesson_images
WHERE lesson_id = $1 AND version = $2;

-- name: CreateLessonImage :exec
INSERT INTO lesson_images (lesson_id, version, file_id)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: FindQuizByModuleID :one
SELECT id, module_id, title, passing_score, version
FROM quizzes
WHERE module_id = $1;

-- name: FindQuizByID :one
SELECT id, module_id, title, passing_score, version
FROM quizzes
WHERE id = $1;

-- name: ListQuestionsByQuizID :many
SELECT id, quiz_id, text, explanation, lesson_id, sort_order
FROM questions
WHERE quiz_id = $1
ORDER BY sort_order;

-- name: ListOptionsByQuestionID :many
SELECT id, question_id, text, is_correct, sort_order
FROM question_options
WHERE question_id = $1
ORDER BY sort_order;

-- name: CreateQuiz :one
INSERT INTO quizzes (module_id, title, passing_score, version)
VALUES ($1, $2, $3, 1)
RETURNING id, module_id, title, passing_score, version;

-- name: UpdateQuiz :one
UPDATE quizzes
SET title = $2,
    passing_score = $3,
    version = version + 1,
    updated_at = now()
WHERE module_id = $1
RETURNING id, module_id, title, passing_score, version;

-- name: DeleteQuestionOptionsByQuizID :exec
DELETE FROM question_options
WHERE question_id IN (SELECT id FROM questions WHERE quiz_id = $1);

-- name: DeleteQuestionsByQuizID :exec
DELETE FROM questions
WHERE quiz_id = $1;

-- name: CreateQuestion :one
INSERT INTO questions (quiz_id, text, explanation, lesson_id, sort_order)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: CreateQuestionOption :one
INSERT INTO question_options (question_id, text, is_correct, sort_order)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: CountQuestionsByQuizID :one
SELECT count(*)
FROM questions
WHERE quiz_id = $1;

-- name: CountActiveLessonsByModule :one
SELECT count(*)
FROM lessons
WHERE module_id = $1 AND deleted_at IS NULL;

-- name: SetLessonIndexStatus :exec
UPDATE lessons
SET index_status = $2, index_error = $3, updated_at = now()
WHERE id = $1 AND version = $4 AND deleted_at IS NULL;

-- name: DeleteModuleQuestionOptions :exec
DELETE FROM question_options
WHERE question_id IN (
    SELECT q.id FROM questions q
    JOIN quizzes z ON z.id = q.quiz_id
    WHERE z.module_id = $1
);

-- name: DeleteModuleQuestions :exec
DELETE FROM questions
WHERE quiz_id IN (SELECT id FROM quizzes WHERE module_id = $1);

-- name: DeleteModuleQuizzes :exec
DELETE FROM quizzes WHERE module_id = $1;

-- name: DeleteModuleLessonImages :exec
DELETE FROM lesson_images
WHERE lesson_id IN (SELECT id FROM lessons WHERE module_id = $1);

-- name: DeleteModuleLessonVersions :exec
DELETE FROM lesson_versions
WHERE lesson_id IN (SELECT id FROM lessons WHERE module_id = $1);

-- name: DeleteModuleLessons :exec
DELETE FROM lessons WHERE module_id = $1;
