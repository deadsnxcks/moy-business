package content

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
)

type fakeContentRepo struct {
	modules   map[uuid.UUID]models.Module
	lessons   map[uuid.UUID]models.Lesson
	activeIDs map[uuid.UUID][]uuid.UUID
	savedQuiz *models.NewQuiz
	reordered []uuid.UUID
}

func newFakeContentRepo() *fakeContentRepo {
	return &fakeContentRepo{
		modules:   make(map[uuid.UUID]models.Module),
		lessons:   make(map[uuid.UUID]models.Lesson),
		activeIDs: make(map[uuid.UUID][]uuid.UUID),
	}
}

func (f *fakeContentRepo) ListModules(_ context.Context) ([]models.Module, error) {
	result := make([]models.Module, 0, len(f.modules))
	for _, module := range f.modules {
		result = append(result, module)
	}

	return result, nil
}

func (f *fakeContentRepo) FindModuleByID(_ context.Context, id uuid.UUID) (models.Module, error) {
	module, ok := f.modules[id]
	if !ok {
		return models.Module{}, domain.ErrNotFound
	}

	return module, nil
}

func (f *fakeContentRepo) ListLessonsByModule(_ context.Context, moduleID uuid.UUID) ([]models.Lesson, error) {
	result := make([]models.Lesson, 0)
	for _, lesson := range f.lessons {
		if lesson.ModuleID == moduleID {
			result = append(result, lesson)
		}
	}

	return result, nil
}

func (f *fakeContentRepo) FindLessonByID(_ context.Context, id uuid.UUID) (models.Lesson, error) {
	lesson, ok := f.lessons[id]
	if !ok {
		return models.Lesson{}, domain.ErrNotFound
	}

	return lesson, nil
}

func (f *fakeContentRepo) CreateLesson(_ context.Context, in models.NewLesson) (models.Lesson, error) {
	lesson := models.Lesson{
		ID:                      uuid.New(),
		ModuleID:                in.ModuleID,
		Title:                   in.Title,
		Type:                    in.Type,
		Content:                 in.Content,
		FileID:                  in.FileID,
		ImageIDs:                in.ImageIDs,
		RequiresAcknowledgement: in.RequiresAcknowledgement,
		Version:                 1,
		IndexStatus:             models.IndexPending,
	}
	f.lessons[lesson.ID] = lesson

	return lesson, nil
}

func (f *fakeContentRepo) UpdateLesson(_ context.Context, id uuid.UUID, in models.NewLesson) (models.Lesson, error) {
	lesson, ok := f.lessons[id]
	if !ok {
		return models.Lesson{}, domain.ErrNotFound
	}

	lesson.Title = in.Title
	lesson.Type = in.Type
	lesson.Content = in.Content
	lesson.FileID = in.FileID
	lesson.ImageIDs = in.ImageIDs
	lesson.RequiresAcknowledgement = in.RequiresAcknowledgement
	lesson.Version++
	f.lessons[id] = lesson

	return lesson, nil
}

func (f *fakeContentRepo) SoftDeleteLesson(_ context.Context, id uuid.UUID) error {
	delete(f.lessons, id)

	return nil
}

func (f *fakeContentRepo) ListActiveLessonIDs(_ context.Context, moduleID uuid.UUID) ([]uuid.UUID, error) {
	return f.activeIDs[moduleID], nil
}

func (f *fakeContentRepo) ReorderLessons(_ context.Context, _ uuid.UUID, lessonIDs []uuid.UUID) error {
	f.reordered = lessonIDs

	return nil
}

func (f *fakeContentRepo) FindQuizByModuleID(_ context.Context, _ uuid.UUID) (*models.Quiz, error) {
	return nil, nil
}

func (f *fakeContentRepo) SaveQuiz(_ context.Context, in models.NewQuiz) (*models.Quiz, error) {
	f.savedQuiz = &in

	return &models.Quiz{
		ID:           uuid.New(),
		ModuleID:     in.ModuleID,
		Title:        in.Title,
		PassingScore: in.PassingScore,
		Version:      1,
		Questions:    nil,
	}, nil
}

type fakeFileRepo struct {
	files map[uuid.UUID]models.File
}

func (f *fakeFileRepo) FindFileByID(_ context.Context, id uuid.UUID) (models.File, error) {
	file, ok := f.files[id]
	if !ok {
		return models.File{}, domain.ErrNotFound
	}

	return file, nil
}

func contentFixture() (*fakeContentRepo, *fakeFileRepo, uuid.UUID, uuid.UUID) {
	repo := newFakeContentRepo()
	files := &fakeFileRepo{files: make(map[uuid.UUID]models.File)}

	moduleID := uuid.New()
	repo.modules[moduleID] = models.Module{
		ID:           moduleID,
		Code:         "COMPANY",
		Title:        "Компания",
		RequiresQuiz: true,
	}

	officeID := uuid.New()
	repo.modules[officeID] = models.Module{
		ID:           officeID,
		Code:         "OFFICE",
		Title:        "Офис",
		RequiresQuiz: false,
	}

	return repo, files, moduleID, officeID
}

func TestCreateLessonRejectsEmptyArticle(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	empty := "   "
	_, err := svc.CreateLesson(context.Background(), moduleID, LessonInput{
		Title:   "Статья",
		Type:    models.LessonArticle,
		Content: &empty,
	})
	if !errors.Is(err, domain.ErrInvalidLesson) {
		t.Fatalf("err = %v, want ErrInvalidLesson", err)
	}
}

func TestCreateLessonPDFRequiresPDFFile(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	fileID := uuid.New()
	files.files[fileID] = models.File{ID: fileID, MimeType: "image/png"}

	_, err := svc.CreateLesson(context.Background(), moduleID, LessonInput{
		Title:  "NDA",
		Type:   models.LessonPDF,
		FileID: &fileID,
	})
	if !errors.Is(err, domain.ErrInvalidLesson) {
		t.Fatalf("err = %v, want ErrInvalidLesson", err)
	}
}

func TestCreateLessonArticle(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	content := "# История"
	lesson, err := svc.CreateLesson(context.Background(), moduleID, LessonInput{
		Title:   "История компании",
		Type:    models.LessonArticle,
		Content: &content,
	})
	if err != nil {
		t.Fatalf("create lesson: %v", err)
	}

	if lesson.Version != 1 || lesson.ModuleID != moduleID {
		t.Fatalf("unexpected lesson: %+v", lesson)
	}
}

func TestSaveQuizRejectsOfficeModule(t *testing.T) {
	repo, files, _, officeID := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	_, err := svc.SaveQuiz(context.Background(), officeID, validQuiz())
	if !errors.Is(err, domain.ErrInvalidQuiz) {
		t.Fatalf("err = %v, want ErrInvalidQuiz", err)
	}
}

func TestSaveQuizRejectsEmptyQuestions(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	quiz := validQuiz()
	quiz.Questions = nil

	_, err := svc.SaveQuiz(context.Background(), moduleID, quiz)
	if !errors.Is(err, domain.ErrInvalidQuiz) {
		t.Fatalf("err = %v, want ErrInvalidQuiz", err)
	}
}

func TestSaveQuizRejectsTwoCorrectOptions(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	quiz := validQuiz()
	quiz.Questions[0].Options[1].IsCorrect = true

	_, err := svc.SaveQuiz(context.Background(), moduleID, quiz)
	if !errors.Is(err, domain.ErrInvalidQuiz) {
		t.Fatalf("err = %v, want ErrInvalidQuiz", err)
	}
}

func TestSaveQuizRejectsInvalidPassingScore(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	quiz := validQuiz()
	quiz.PassingScore = 0

	_, err := svc.SaveQuiz(context.Background(), moduleID, quiz)
	if !errors.Is(err, domain.ErrInvalidQuiz) {
		t.Fatalf("err = %v, want ErrInvalidQuiz", err)
	}
}

func TestSaveQuizRejectsLessonFromAnotherModule(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	otherModuleID := uuid.New()
	lessonID := uuid.New()
	repo.lessons[lessonID] = models.Lesson{ID: lessonID, ModuleID: otherModuleID}

	quiz := validQuiz()
	quiz.Questions[0].LessonID = &lessonID

	_, err := svc.SaveQuiz(context.Background(), moduleID, quiz)
	if !errors.Is(err, domain.ErrInvalidQuiz) {
		t.Fatalf("err = %v, want ErrInvalidQuiz", err)
	}
}

func TestSaveQuizValid(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	lessonID := uuid.New()
	repo.lessons[lessonID] = models.Lesson{ID: lessonID, ModuleID: moduleID}

	quiz := validQuiz()
	quiz.Questions[0].LessonID = &lessonID

	saved, err := svc.SaveQuiz(context.Background(), moduleID, quiz)
	if err != nil {
		t.Fatalf("save quiz: %v", err)
	}

	if repo.savedQuiz == nil || saved.ModuleID != moduleID {
		t.Fatal("quiz was not saved")
	}
}

func TestReorderRejectsIncompleteList(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	first := uuid.New()
	second := uuid.New()
	repo.activeIDs[moduleID] = []uuid.UUID{first, second}

	err := svc.ReorderLessons(context.Background(), moduleID, []uuid.UUID{first})
	if !errors.Is(err, domain.ErrInvalidLesson) {
		t.Fatalf("err = %v, want ErrInvalidLesson", err)
	}
}

func TestReorderRejectsDuplicates(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	first := uuid.New()
	second := uuid.New()
	repo.activeIDs[moduleID] = []uuid.UUID{first, second}

	err := svc.ReorderLessons(context.Background(), moduleID, []uuid.UUID{first, first})
	if !errors.Is(err, domain.ErrInvalidLesson) {
		t.Fatalf("err = %v, want ErrInvalidLesson", err)
	}
}

func TestReorderValid(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	first := uuid.New()
	second := uuid.New()
	repo.activeIDs[moduleID] = []uuid.UUID{first, second}

	order := []uuid.UUID{second, first}
	if err := svc.ReorderLessons(context.Background(), moduleID, order); err != nil {
		t.Fatalf("reorder: %v", err)
	}

	if len(repo.reordered) != 2 || repo.reordered[0] != second {
		t.Fatal("order was not applied")
	}
}

func validQuiz() models.NewQuiz {
	return models.NewQuiz{
		Title:        "Тест",
		PassingScore: 80,
		Questions: []models.NewQuestion{
			{
				Text:        "Вопрос?",
				Explanation: "Пояснение",
				Options: []models.NewOption{
					{Text: "Верно", IsCorrect: true},
					{Text: "Неверно", IsCorrect: false},
				},
			},
		},
	}
}

func (f *fakeContentRepo) SetLessonIndexStatus(
	_ context.Context,
	_ uuid.UUID,
	_ int,
	_ models.IndexStatus,
	_ *string,
) error {
	return nil
}

func (f *fakeContentRepo) FindFirstRouteID(_ context.Context) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (f *fakeContentRepo) CreateModule(_ context.Context, in models.NewModule) (models.Module, error) {
	routeID := uuid.New()
	if in.RouteID != nil {
		routeID = *in.RouteID
	}

	return models.Module{
		ID:           uuid.New(),
		RouteID:      routeID,
		Code:         in.Code,
		Title:        in.Title,
		Description:  in.Description,
		RequiresQuiz: in.RequiresQuiz,
	}, nil
}

func TestCreateModuleNormalizesCode(t *testing.T) {
	repo, files, _, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	module, err := svc.CreateModule(context.Background(), ModuleInput{
		Code:         "  service  ",
		Title:        "Сервис и поддержка",
		RequiresQuiz: true,
	})
	if err != nil {
		t.Fatalf("create module: %v", err)
	}

	if module.Code != "SERVICE" {
		t.Fatalf("code = %q, want SERVICE", module.Code)
	}
	if !module.RequiresQuiz {
		t.Fatal("requires_quiz must be true")
	}
}

func TestCreateModuleRejectsInvalidCode(t *testing.T) {
	repo, files, _, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	_, err := svc.CreateModule(context.Background(), ModuleInput{
		Code:  "bad code",
		Title: "Модуль",
	})
	if !errors.Is(err, domain.ErrInvalidModule) {
		t.Fatalf("err = %v, want ErrInvalidModule", err)
	}
}

func TestCreateModuleRejectsEmptyTitle(t *testing.T) {
	repo, files, _, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	_, err := svc.CreateModule(context.Background(), ModuleInput{Code: "TEAM2"})
	if !errors.Is(err, domain.ErrInvalidModule) {
		t.Fatalf("err = %v, want ErrInvalidModule", err)
	}
}

func (f *fakeContentRepo) UpdateModule(_ context.Context, id uuid.UUID, in models.NewModule) (models.Module, error) {
	module, ok := f.modules[id]
	if !ok {
		return models.Module{}, domain.ErrNotFound
	}

	module.Code = in.Code
	module.Title = in.Title
	module.Description = in.Description
	module.RequiresQuiz = in.RequiresQuiz
	f.modules[id] = module

	return module, nil
}

func (f *fakeContentRepo) DeleteModule(_ context.Context, id uuid.UUID) error {
	delete(f.modules, id)

	return nil
}

func (f *fakeContentRepo) ReorderModules(_ context.Context, _ []uuid.UUID) error {
	return nil
}

func TestUpdateModuleNormalizesCode(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	module, err := svc.UpdateModule(context.Background(), moduleID, ModuleInput{
		Code:         " company_2 ",
		Title:        "Компания 2",
		RequiresQuiz: true,
	})
	if err != nil {
		t.Fatalf("update module: %v", err)
	}

	if module.Code != "COMPANY_2" {
		t.Fatalf("code = %q, want COMPANY_2", module.Code)
	}
}

func TestUpdateModuleRejectsInvalidCode(t *testing.T) {
	repo, files, moduleID, _ := contentFixture()
	svc := New(repo, files, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	_, err := svc.UpdateModule(context.Background(), moduleID, ModuleInput{
		Code:  "bad-code",
		Title: "Модуль",
	})
	if !errors.Is(err, domain.ErrInvalidModule) {
		t.Fatalf("err = %v, want ErrInvalidModule", err)
	}
}
