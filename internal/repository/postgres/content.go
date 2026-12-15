package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/internal/repository/postgres/sqlcgen"
)

func (r *Repository) ListModules(ctx context.Context) ([]models.Module, error) {
	rows, err := r.queries.ListModules(ctx)
	if err != nil {
		return nil, err
	}

	modules := make([]models.Module, 0, len(rows))
	for _, row := range rows {
		modules = append(modules, models.Module{
			ID:              row.ID,
			RouteID:         row.RouteID,
			Code:            row.Code,
			Title:           row.Title,
			Description:     row.Description,
			SortOrder:       int(row.SortOrder),
			IsPreOnboarding: row.IsPreOnboarding,
			RequiresQuiz:    row.RequiresQuiz,
			LessonCount:     int(row.LessonCount),
			QuizID:          row.QuizID,
		})
	}

	return modules, nil
}

func (r *Repository) FindModuleByID(ctx context.Context, id uuid.UUID) (models.Module, error) {
	row, err := r.queries.FindModuleByID(ctx, id)
	if err != nil {
		return models.Module{}, mapErr(err)
	}

	return models.Module{
		ID:              row.ID,
		RouteID:         row.RouteID,
		Code:            row.Code,
		Title:           row.Title,
		Description:     row.Description,
		SortOrder:       int(row.SortOrder),
		IsPreOnboarding: row.IsPreOnboarding,
		RequiresQuiz:    row.RequiresQuiz,
		LessonCount:     int(row.LessonCount),
		QuizID:          row.QuizID,
	}, nil
}

func (r *Repository) ListLessonsByModule(ctx context.Context, moduleID uuid.UUID) ([]models.Lesson, error) {
	rows, err := r.queries.ListLessonsByModule(ctx, moduleID)
	if err != nil {
		return nil, err
	}

	lessons := make([]models.Lesson, 0, len(rows))
	for _, row := range rows {
		images, err := r.queries.ListLessonImages(ctx, sqlcgen.ListLessonImagesParams{
			LessonID: row.ID,
			Version:  row.Version,
		})
		if err != nil {
			return nil, err
		}

		lessons = append(lessons, models.Lesson{
			ID:                      row.ID,
			ModuleID:                row.ModuleID,
			Title:                   row.Title,
			Type:                    models.LessonType(row.Type),
			Content:                 row.Content,
			FileID:                  row.FileID,
			ImageIDs:                images,
			SortOrder:               int(row.SortOrder),
			RequiresAcknowledgement: row.RequiresAcknowledgement,
			Version:                 int(row.Version),
			IndexStatus:             models.IndexStatus(row.IndexStatus),
			IndexError:              row.IndexError,
			UpdatedAt:               row.UpdatedAt,
		})
	}

	return lessons, nil
}

func (r *Repository) FindLessonByID(ctx context.Context, id uuid.UUID) (models.Lesson, error) {
	row, err := r.queries.FindLessonByID(ctx, id)
	if err != nil {
		return models.Lesson{}, mapErr(err)
	}

	images, err := r.queries.ListLessonImages(ctx, sqlcgen.ListLessonImagesParams{
		LessonID: row.ID,
		Version:  row.Version,
	})
	if err != nil {
		return models.Lesson{}, err
	}

	return models.Lesson{
		ID:                      row.ID,
		ModuleID:                row.ModuleID,
		Title:                   row.Title,
		Type:                    models.LessonType(row.Type),
		Content:                 row.Content,
		FileID:                  row.FileID,
		ImageIDs:                images,
		SortOrder:               int(row.SortOrder),
		RequiresAcknowledgement: row.RequiresAcknowledgement,
		Version:                 int(row.Version),
		IndexStatus:             models.IndexStatus(row.IndexStatus),
		IndexError:              row.IndexError,
		UpdatedAt:               row.UpdatedAt,
	}, nil
}

func (r *Repository) CreateLesson(ctx context.Context, in models.NewLesson) (models.Lesson, error) {
	const op = "repository.postgres.CreateLesson"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Lesson{}, fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	order, err := q.NextLessonSortOrder(ctx, in.ModuleID)
	if err != nil {
		return models.Lesson{}, fmt.Errorf("%s: next order: %w", op, err)
	}

	created, err := q.CreateLesson(ctx, sqlcgen.CreateLessonParams{
		ModuleID:                in.ModuleID,
		Title:                   in.Title,
		Type:                    string(in.Type),
		Content:                 in.Content,
		FileID:                  in.FileID,
		SortOrder:               int32(order),
		RequiresAcknowledgement: in.RequiresAcknowledgement,
	})
	if err != nil {
		return models.Lesson{}, fmt.Errorf("%s: create lesson: %w", op, err)
	}

	row, err := q.FindLessonByID(ctx, created.ID)
	if err != nil {
		return models.Lesson{}, fmt.Errorf("%s: load lesson: %w", op, err)
	}

	if err := q.CreateLessonVersion(ctx, sqlcgen.CreateLessonVersionParams{
		LessonID: row.ID,
		Version:  row.Version,
		Title:    row.Title,
		Content:  row.Content,
		FileID:   row.FileID,
	}); err != nil {
		return models.Lesson{}, fmt.Errorf("%s: create version: %w", op, err)
	}

	if err := saveLessonImages(ctx, q, row.ID, row.Version, in.ImageIDs); err != nil {
		return models.Lesson{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return models.Lesson{}, fmt.Errorf("%s: commit: %w", op, err)
	}

	return lessonFromRow(row, in.ImageIDs), nil
}

func (r *Repository) UpdateLesson(ctx context.Context, id uuid.UUID, in models.NewLesson) (models.Lesson, error) {
	const op = "repository.postgres.UpdateLesson"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Lesson{}, fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	updated, err := q.UpdateLesson(ctx, sqlcgen.UpdateLessonParams{
		ID:                      id,
		Title:                   in.Title,
		Type:                    string(in.Type),
		Content:                 in.Content,
		FileID:                  in.FileID,
		RequiresAcknowledgement: in.RequiresAcknowledgement,
	})
	if err != nil {
		return models.Lesson{}, mapErr(err)
	}

	row, err := q.FindLessonByID(ctx, updated.ID)
	if err != nil {
		return models.Lesson{}, fmt.Errorf("%s: load lesson: %w", op, err)
	}

	if err := q.CreateLessonVersion(ctx, sqlcgen.CreateLessonVersionParams{
		LessonID: row.ID,
		Version:  row.Version,
		Title:    row.Title,
		Content:  row.Content,
		FileID:   row.FileID,
	}); err != nil {
		return models.Lesson{}, fmt.Errorf("%s: create version: %w", op, err)
	}

	if err := saveLessonImages(ctx, q, row.ID, row.Version, in.ImageIDs); err != nil {
		return models.Lesson{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return models.Lesson{}, fmt.Errorf("%s: commit: %w", op, err)
	}

	return lessonFromRow(row, in.ImageIDs), nil
}

func (r *Repository) SoftDeleteLesson(ctx context.Context, id uuid.UUID) error {
	return r.queries.SoftDeleteLesson(ctx, id)
}

func (r *Repository) ListActiveLessonIDs(ctx context.Context, moduleID uuid.UUID) ([]uuid.UUID, error) {
	return r.queries.ListActiveLessonIDs(ctx, moduleID)
}

func (r *Repository) ReorderLessons(ctx context.Context, moduleID uuid.UUID, lessonIDs []uuid.UUID) error {
	const op = "repository.postgres.ReorderLessons"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	if err := q.ShiftLessonOrder(ctx, moduleID); err != nil {
		return fmt.Errorf("%s: shift: %w", op, err)
	}

	for i, lessonID := range lessonIDs {
		if err := q.SetLessonOrder(ctx, sqlcgen.SetLessonOrderParams{
			ID:        lessonID,
			SortOrder: int32(i + 1),
		}); err != nil {
			return fmt.Errorf("%s: set order: %w", op, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%s: commit: %w", op, err)
	}

	return nil
}

func (r *Repository) FindQuizByModuleID(ctx context.Context, moduleID uuid.UUID) (*models.Quiz, error) {
	quiz, err := r.queries.FindQuizByModuleID(ctx, moduleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}

		return nil, err
	}

	return r.loadQuiz(ctx, quiz.ID, quiz.ModuleID, quiz.Title, int(quiz.PassingScore), int(quiz.Version))
}

func (r *Repository) FindQuizByID(ctx context.Context, id uuid.UUID) (*models.Quiz, error) {
	quiz, err := r.queries.FindQuizByID(ctx, id)
	if err != nil {
		return nil, mapErr(err)
	}

	return r.loadQuiz(ctx, quiz.ID, quiz.ModuleID, quiz.Title, int(quiz.PassingScore), int(quiz.Version))
}

func (r *Repository) loadQuiz(
	ctx context.Context,
	quizID, moduleID uuid.UUID,
	title string,
	passingScore, version int,
) (*models.Quiz, error) {
	questions, err := r.queries.ListQuestionsByQuizID(ctx, quizID)
	if err != nil {
		return nil, err
	}

	result := &models.Quiz{
		ID:           quizID,
		ModuleID:     moduleID,
		Title:        title,
		PassingScore: passingScore,
		Version:      version,
		Questions:    make([]models.Question, 0, len(questions)),
	}

	for _, question := range questions {
		options, err := r.queries.ListOptionsByQuestionID(ctx, question.ID)
		if err != nil {
			return nil, err
		}

		q := models.Question{
			ID:          question.ID,
			Text:        question.Text,
			Explanation: question.Explanation,
			LessonID:    question.LessonID,
			SortOrder:   int(question.SortOrder),
			Options:     make([]models.Option, 0, len(options)),
		}

		for _, option := range options {
			q.Options = append(q.Options, models.Option{
				ID:        option.ID,
				Text:      option.Text,
				IsCorrect: option.IsCorrect,
				SortOrder: int(option.SortOrder),
			})
		}

		result.Questions = append(result.Questions, q)
	}

	return result, nil
}

func (r *Repository) SaveQuiz(ctx context.Context, in models.NewQuiz) (*models.Quiz, error) {
	const op = "repository.postgres.SaveQuiz"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	var (
		quizID      uuid.UUID
		quizTitle   string
		passing     int32
		quizVersion int32
	)

	existing, err := q.FindQuizByModuleID(ctx, in.ModuleID)
	switch {
	case err == nil:
		quizID = existing.ID

		updated, err := q.UpdateQuiz(ctx, sqlcgen.UpdateQuizParams{
			ModuleID:     in.ModuleID,
			Title:        in.Title,
			PassingScore: int32(in.PassingScore),
		})
		if err != nil {
			return nil, fmt.Errorf("%s: update quiz: %w", op, err)
		}

		quizTitle = updated.Title
		passing = updated.PassingScore
		quizVersion = updated.Version

		if err := q.DeleteQuestionOptionsByQuizID(ctx, quizID); err != nil {
			return nil, fmt.Errorf("%s: delete options: %w", op, err)
		}

		if err := q.DeleteQuestionsByQuizID(ctx, quizID); err != nil {
			return nil, fmt.Errorf("%s: delete questions: %w", op, err)
		}
	case errors.Is(err, pgx.ErrNoRows):
		created, err := q.CreateQuiz(ctx, sqlcgen.CreateQuizParams{
			ModuleID:     in.ModuleID,
			Title:        in.Title,
			PassingScore: int32(in.PassingScore),
		})
		if err != nil {
			return nil, fmt.Errorf("%s: create quiz: %w", op, err)
		}

		quizID = created.ID
		quizTitle = created.Title
		passing = created.PassingScore
		quizVersion = created.Version
	default:
		return nil, fmt.Errorf("%s: find quiz: %w", op, err)
	}

	result := &models.Quiz{
		ID:           quizID,
		ModuleID:     in.ModuleID,
		Title:        quizTitle,
		PassingScore: int(passing),
		Version:      int(quizVersion),
		Questions:    make([]models.Question, 0, len(in.Questions)),
	}

	for questionIndex, question := range in.Questions {
		questionID, err := q.CreateQuestion(ctx, sqlcgen.CreateQuestionParams{
			QuizID:      quizID,
			Text:        question.Text,
			Explanation: question.Explanation,
			LessonID:    question.LessonID,
			SortOrder:   int32(questionIndex + 1),
		})
		if err != nil {
			return nil, fmt.Errorf("%s: create question: %w", op, err)
		}

		savedQuestion := models.Question{
			ID:          questionID,
			Text:        question.Text,
			Explanation: question.Explanation,
			LessonID:    question.LessonID,
			SortOrder:   questionIndex + 1,
			Options:     make([]models.Option, 0, len(question.Options)),
		}

		for optionIndex, option := range question.Options {
			optionID, err := q.CreateQuestionOption(ctx, sqlcgen.CreateQuestionOptionParams{
				QuestionID: questionID,
				Text:       option.Text,
				IsCorrect:  option.IsCorrect,
				SortOrder:  int32(optionIndex + 1),
			})
			if err != nil {
				return nil, fmt.Errorf("%s: create option: %w", op, err)
			}

			savedQuestion.Options = append(savedQuestion.Options, models.Option{
				ID:        optionID,
				Text:      option.Text,
				IsCorrect: option.IsCorrect,
				SortOrder: optionIndex + 1,
			})
		}

		result.Questions = append(result.Questions, savedQuestion)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("%s: commit: %w", op, err)
	}

	return result, nil
}

func saveLessonImages(
	ctx context.Context,
	q *sqlcgen.Queries,
	lessonID uuid.UUID,
	version int32,
	imageIDs []uuid.UUID,
) error {
	if err := q.DeleteLessonImages(ctx, sqlcgen.DeleteLessonImagesParams{
		LessonID: lessonID,
		Version:  version,
	}); err != nil {
		return err
	}

	for _, imageID := range imageIDs {
		if err := q.CreateLessonImage(ctx, sqlcgen.CreateLessonImageParams{
			LessonID: lessonID,
			Version:  version,
			FileID:   imageID,
		}); err != nil {
			return err
		}
	}

	return nil
}

func lessonFromRow(row sqlcgen.FindLessonByIDRow, images []uuid.UUID) models.Lesson {
	return models.Lesson{
		ID:                      row.ID,
		ModuleID:                row.ModuleID,
		Title:                   row.Title,
		Type:                    models.LessonType(row.Type),
		Content:                 row.Content,
		FileID:                  row.FileID,
		ImageIDs:                images,
		SortOrder:               int(row.SortOrder),
		RequiresAcknowledgement: row.RequiresAcknowledgement,
		Version:                 int(row.Version),
		IndexStatus:             models.IndexStatus(row.IndexStatus),
		IndexError:              row.IndexError,
		UpdatedAt:               row.UpdatedAt,
	}
}

func (r *Repository) SetLessonIndexStatus(
	ctx context.Context,
	lessonID uuid.UUID,
	version int,
	status models.IndexStatus,
	indexError *string,
) error {
	return r.queries.SetLessonIndexStatus(ctx, sqlcgen.SetLessonIndexStatusParams{
		ID:          lessonID,
		IndexStatus: string(status),
		IndexError:  indexError,
		Version:     int32(version),
	})
}

func (r *Repository) FindFirstRouteID(ctx context.Context) (uuid.UUID, error) {
	id, err := r.queries.FindFirstRouteID(ctx)
	if err != nil {
		return uuid.Nil, mapErr(err)
	}

	return id, nil
}

func (r *Repository) CreateModule(ctx context.Context, in models.NewModule) (models.Module, error) {
	const op = "repository.postgres.CreateModule"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Module{}, fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	var routeID uuid.UUID
	if in.RouteID != nil {
		routeID = *in.RouteID
	} else {
		routeID, err = q.FindFirstRouteID(ctx)
		if err != nil {
			return models.Module{}, mapErr(err)
		}
	}

	exists, err := q.ModuleCodeExists(ctx, sqlcgen.ModuleCodeExistsParams{
		RouteID: routeID,
		Code:    in.Code,
	})
	if err != nil {
		return models.Module{}, err
	}

	if exists {
		return models.Module{}, domain.ErrInvalidModule
	}

	order, err := q.NextModuleSortOrder(ctx, routeID)
	if err != nil {
		return models.Module{}, fmt.Errorf("%s: next order: %w", op, err)
	}

	row, err := q.CreateModule(ctx, sqlcgen.CreateModuleParams{
		RouteID:      routeID,
		Code:         in.Code,
		Title:        in.Title,
		Description:  in.Description,
		SortOrder:    int32(order),
		RequiresQuiz: in.RequiresQuiz,
	})
	if err != nil {
		return models.Module{}, fmt.Errorf("%s: create: %w", op, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return models.Module{}, fmt.Errorf("%s: commit: %w", op, err)
	}

	return models.Module{
		ID:              row.ID,
		RouteID:         row.RouteID,
		Code:            row.Code,
		Title:           row.Title,
		Description:     row.Description,
		SortOrder:       int(row.SortOrder),
		IsPreOnboarding: row.IsPreOnboarding,
		RequiresQuiz:    row.RequiresQuiz,
	}, nil
}

func (r *Repository) UpdateModule(ctx context.Context, id uuid.UUID, in models.NewModule) (models.Module, error) {
	const op = "repository.postgres.UpdateModule"

	module, err := r.FindModuleByID(ctx, id)
	if err != nil {
		return models.Module{}, err
	}

	if module.IsPreOnboarding && module.Code != in.Code {
		return models.Module{}, domain.ErrInvalidModule
	}

	if !in.RequiresQuiz {
		quiz, err := r.FindQuizByModuleID(ctx, id)
		if err != nil {
			return models.Module{}, err
		}

		if quiz != nil {
			return models.Module{}, domain.ErrInvalidModule
		}
	}

	taken, err := r.queries.ModuleCodeTaken(ctx, sqlcgen.ModuleCodeTakenParams{
		RouteID: module.RouteID,
		Code:    in.Code,
		ID:      id,
	})
	if err != nil {
		return models.Module{}, err
	}

	if taken {
		return models.Module{}, domain.ErrInvalidModule
	}

	row, err := r.queries.UpdateModule(ctx, sqlcgen.UpdateModuleParams{
		ID:           id,
		Code:         in.Code,
		Title:        in.Title,
		Description:  in.Description,
		RequiresQuiz: in.RequiresQuiz,
	})
	if err != nil {
		return models.Module{}, fmt.Errorf("%s: update: %w", op, err)
	}

	return models.Module{
		ID:              row.ID,
		RouteID:         row.RouteID,
		Code:            row.Code,
		Title:           row.Title,
		Description:     row.Description,
		SortOrder:       int(row.SortOrder),
		IsPreOnboarding: row.IsPreOnboarding,
		RequiresQuiz:    row.RequiresQuiz,
		LessonCount:     module.LessonCount,
		QuizID:          module.QuizID,
	}, nil
}

func (r *Repository) ReorderModules(ctx context.Context, moduleIDs []uuid.UUID) error {
	const op = "repository.postgres.ReorderModules"

	if len(moduleIDs) == 0 {
		return domain.ErrInvalidModule
	}

	first, err := r.FindModuleByID(ctx, moduleIDs[0])
	if err != nil {
		return err
	}

	rows, err := r.pool.Query(ctx, `SELECT id, is_pre_onboarding FROM modules WHERE route_id = $1`, first.RouteID)
	if err != nil {
		return fmt.Errorf("%s: list: %w", op, err)
	}

	defer rows.Close()

	existing := make(map[uuid.UUID]bool, len(moduleIDs))
	var preOnboarding *uuid.UUID

	for rows.Next() {
		var id uuid.UUID
		var isPre bool

		if err := rows.Scan(&id, &isPre); err != nil {
			return fmt.Errorf("%s: scan: %w", op, err)
		}

		existing[id] = true

		if isPre {
			pre := id
			preOnboarding = &pre
		}
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("%s: rows: %w", op, err)
	}

	if len(existing) != len(moduleIDs) {
		return domain.ErrInvalidModule
	}

	if preOnboarding != nil && moduleIDs[0] != *preOnboarding {
		return domain.ErrInvalidModule
	}

	seen := make(map[uuid.UUID]bool, len(moduleIDs))
	for _, id := range moduleIDs {
		if !existing[id] || seen[id] {
			return domain.ErrInvalidModule
		}

		seen[id] = true
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("%s: begin: %w", op, err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `UPDATE modules SET sort_order = sort_order + 1000 WHERE route_id = $1`, first.RouteID); err != nil {
		return fmt.Errorf("%s: shift: %w", op, err)
	}

	for i, id := range moduleIDs {
		if _, err := tx.Exec(ctx, `UPDATE modules SET sort_order = $2 WHERE id = $1`, id, i); err != nil {
			return fmt.Errorf("%s: set order: %w", op, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%s: commit: %w", op, err)
	}

	return nil
}

func (r *Repository) DeleteModule(ctx context.Context, id uuid.UUID) error {
	const op = "repository.postgres.DeleteModule"

	module, err := r.FindModuleByID(ctx, id)
	if err != nil {
		return err
	}

	if module.IsPreOnboarding {
		return domain.ErrInvalidModule
	}

	deps, err := r.queries.ModuleDependencies(ctx, id)
	if err != nil {
		return err
	}

	if deps.ProgressCount > 0 || deps.DecisionCount > 0 {
		return domain.ErrModuleNotEmpty
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	if err := q.DeleteModuleQuestionOptions(ctx, id); err != nil {
		return fmt.Errorf("%s: delete options: %w", op, err)
	}

	if err := q.DeleteModuleQuestions(ctx, id); err != nil {
		return fmt.Errorf("%s: delete questions: %w", op, err)
	}

	if err := q.DeleteModuleQuizzes(ctx, id); err != nil {
		return fmt.Errorf("%s: delete quizzes: %w", op, err)
	}

	if err := q.DeleteModuleLessonImages(ctx, id); err != nil {
		return fmt.Errorf("%s: delete lesson images: %w", op, err)
	}

	if err := q.DeleteModuleLessonVersions(ctx, id); err != nil {
		return fmt.Errorf("%s: delete lesson versions: %w", op, err)
	}

	if err := q.DeleteModuleLessons(ctx, id); err != nil {
		return fmt.Errorf("%s: delete lessons: %w", op, err)
	}

	if err := q.DeleteModule(ctx, id); err != nil {
		return fmt.Errorf("%s: delete module: %w", op, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%s: commit: %w", op, err)
	}

	return nil
}
