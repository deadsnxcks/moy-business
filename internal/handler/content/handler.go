package content

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"moy-business/internal/domain/models"
	"moy-business/internal/handler/httpx"
	contentsvc "moy-business/internal/service/content"
)

type Service interface {
	ListModules(ctx context.Context) ([]models.Module, error)
	CreateModule(ctx context.Context, in contentsvc.ModuleInput) (models.Module, error)
	UpdateModule(ctx context.Context, id uuid.UUID, in contentsvc.ModuleInput) (models.Module, error)
	DeleteModule(ctx context.Context, id uuid.UUID) error
	ReorderModules(ctx context.Context, moduleIDs []uuid.UUID) error
	GetModule(ctx context.Context, id uuid.UUID) (contentsvc.ModuleDetails, error)
	ListLessons(ctx context.Context, moduleID uuid.UUID) ([]models.Lesson, error)
	CreateLesson(ctx context.Context, moduleID uuid.UUID, in contentsvc.LessonInput) (models.Lesson, error)
	UpdateLesson(ctx context.Context, id uuid.UUID, in contentsvc.LessonInput) (models.Lesson, error)
	DeleteLesson(ctx context.Context, id uuid.UUID) error
	ReorderLessons(ctx context.Context, moduleID uuid.UUID, lessonIDs []uuid.UUID) error
	GetQuiz(ctx context.Context, moduleID uuid.UUID) (*models.Quiz, error)
	SaveQuiz(ctx context.Context, moduleID uuid.UUID, in models.NewQuiz) (*models.Quiz, error)
}

type Handler struct {
	svc Service
}

func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

type moduleDTO struct {
	ID              string  `json:"id"`
	Code            string  `json:"code"`
	Title           string  `json:"title"`
	Description     string  `json:"description"`
	Order           int     `json:"order"`
	IsPreOnboarding bool    `json:"is_pre_onboarding"`
	RequiresQuiz    bool    `json:"requires_quiz"`
	LessonCount     int     `json:"lesson_count"`
	QuizID          *string `json:"quiz_id"`
}

type lessonDTO struct {
	ID                      string   `json:"id"`
	ModuleID                string   `json:"module_id"`
	Title                   string   `json:"title"`
	Type                    string   `json:"type"`
	Content                 *string  `json:"content"`
	FileID                  *string  `json:"file_id"`
	ImageIDs                []string `json:"image_ids"`
	Order                   int      `json:"order"`
	RequiresAcknowledgement bool     `json:"requires_acknowledgement"`
	Version                 int      `json:"version"`
	IndexStatus             string   `json:"index_status"`
	IndexError              *string  `json:"index_error"`
	UpdatedAt               string   `json:"updated_at"`
}

type quizSummaryDTO struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	PassingScore  int    `json:"passing_score"`
	QuestionCount int    `json:"question_count"`
	Version       int    `json:"version"`
}

type moduleDetailsResponse struct {
	moduleDTO
	Lessons []lessonDTO     `json:"lessons"`
	Quiz    *quizSummaryDTO `json:"quiz"`
}

type createModuleRequest struct {
	Code         string  `json:"code" binding:"required"`
	Title        string  `json:"title" binding:"required"`
	Description  string  `json:"description"`
	RequiresQuiz *bool   `json:"requires_quiz"`
	RouteID      *string `json:"route_id"`
}

type moduleOrderRequest struct {
	ModuleIDs []string `json:"module_ids" binding:"required"`
}

type updateModuleRequest struct {
	Code         string `json:"code" binding:"required"`
	Title        string `json:"title" binding:"required"`
	Description  string `json:"description"`
	RequiresQuiz bool   `json:"requires_quiz"`
}

type lessonRequest struct {
	Title                   string   `json:"title" binding:"required"`
	Type                    string   `json:"type" binding:"required,oneof=ARTICLE PDF"`
	Content                 *string  `json:"content"`
	FileID                  *string  `json:"file_id"`
	ImageIDs                []string `json:"image_ids"`
	RequiresAcknowledgement bool     `json:"requires_acknowledgement"`
}

type orderRequest struct {
	LessonIDs []string `json:"lesson_ids" binding:"required"`
}

type optionRequest struct {
	Text      string `json:"text" binding:"required"`
	IsCorrect bool   `json:"is_correct"`
}

type questionRequest struct {
	Text        string          `json:"text" binding:"required"`
	Explanation string          `json:"explanation"`
	LessonID    *string         `json:"lesson_id"`
	Options     []optionRequest `json:"options" binding:"required"`
}

type quizRequest struct {
	Title        string            `json:"title" binding:"required"`
	PassingScore int               `json:"passing_score" binding:"required"`
	Questions    []questionRequest `json:"questions" binding:"required"`
}

type optionResponse struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	IsCorrect bool   `json:"is_correct"`
}

type questionResponse struct {
	ID          string           `json:"id"`
	Text        string           `json:"text"`
	Explanation string           `json:"explanation"`
	LessonID    *string          `json:"lesson_id"`
	Options     []optionResponse `json:"options"`
}

type quizResponse struct {
	ID           string             `json:"id"`
	ModuleID     string             `json:"module_id"`
	Title        string             `json:"title"`
	PassingScore int                `json:"passing_score"`
	Version      int                `json:"version"`
	Questions    []questionResponse `json:"questions"`
}

func (h *Handler) ListModules(c *gin.Context) {
	modules, err := h.svc.ListModules(c.Request.Context())
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	items := make([]moduleDTO, 0, len(modules))
	for _, module := range modules {
		items = append(items, toModuleDTO(module))
	}

	c.JSON(http.StatusOK, items)
}

func (h *Handler) CreateModule(c *gin.Context) {
	var req createModuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	requiresQuiz := true
	if req.RequiresQuiz != nil {
		requiresQuiz = *req.RequiresQuiz
	}

	input := contentsvc.ModuleInput{
		Code:         req.Code,
		Title:        req.Title,
		Description:  req.Description,
		RequiresQuiz: requiresQuiz,
	}

	if req.RouteID != nil && *req.RouteID != "" {
		routeID, err := uuid.Parse(*req.RouteID)
		if err != nil {
			httpx.RespondValidation(c)

			return
		}

		input.RouteID = &routeID
	}

	module, err := h.svc.CreateModule(c.Request.Context(), input)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusCreated, toModuleDTO(module))
}

func (h *Handler) UpdateModule(c *gin.Context) {
	id, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	var req updateModuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	module, err := h.svc.UpdateModule(c.Request.Context(), id, contentsvc.ModuleInput{
		Code:         req.Code,
		Title:        req.Title,
		Description:  req.Description,
		RequiresQuiz: req.RequiresQuiz,
	})
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toModuleDTO(module))
}

func (h *Handler) DeleteModule(c *gin.Context) {
	id, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	if err := h.svc.DeleteModule(c.Request.Context(), id); err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.Status(http.StatusNoContent)
}

func (h *Handler) ReorderModules(c *gin.Context) {
	var req moduleOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	moduleIDs, ok := httpx.ParseUUIDs(c, req.ModuleIDs)
	if !ok {
		return
	}

	if err := h.svc.ReorderModules(c.Request.Context(), moduleIDs); err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.Status(http.StatusNoContent)
}

func (h *Handler) GetModule(c *gin.Context) {
	id, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	details, err := h.svc.GetModule(c.Request.Context(), id)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, moduleDetailsResponse{
		moduleDTO: toModuleDTO(details.Module),
		Lessons:   toLessonsDTO(details.Lessons),
		Quiz:      toQuizSummaryDTO(details.Quiz),
	})
}

func (h *Handler) CreateLesson(c *gin.Context) {
	moduleID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	var req lessonRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	in, ok := toLessonInput(c, req)
	if !ok {
		return
	}

	lesson, err := h.svc.CreateLesson(c.Request.Context(), moduleID, in)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusCreated, toLessonDTO(lesson))
}

func (h *Handler) UpdateLesson(c *gin.Context) {
	id, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	var req lessonRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	in, ok := toLessonInput(c, req)
	if !ok {
		return
	}

	lesson, err := h.svc.UpdateLesson(c.Request.Context(), id, in)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toLessonDTO(lesson))
}

func (h *Handler) DeleteLesson(c *gin.Context) {
	id, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	if err := h.svc.DeleteLesson(c.Request.Context(), id); err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.Status(http.StatusNoContent)
}

func (h *Handler) ReorderLessons(c *gin.Context) {
	moduleID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	var req orderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	lessonIDs, ok := httpx.ParseUUIDs(c, req.LessonIDs)
	if !ok {
		return
	}

	if err := h.svc.ReorderLessons(c.Request.Context(), moduleID, lessonIDs); err != nil {
		httpx.RespondError(c, err)

		return
	}

	lessons, err := h.svc.ListLessons(c.Request.Context(), moduleID)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toLessonsDTO(lessons))
}

func (h *Handler) GetQuiz(c *gin.Context) {
	moduleID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	quiz, err := h.svc.GetQuiz(c.Request.Context(), moduleID)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toQuizResponse(quiz))
}

func (h *Handler) SaveQuiz(c *gin.Context) {
	moduleID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	var req quizRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	in, ok := toNewQuiz(c, req)
	if !ok {
		return
	}

	quiz, err := h.svc.SaveQuiz(c.Request.Context(), moduleID, in)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toQuizResponse(quiz))
}

func toLessonInput(c *gin.Context, req lessonRequest) (contentsvc.LessonInput, bool) {
	in := contentsvc.LessonInput{
		Title:                   req.Title,
		Type:                    models.LessonType(req.Type),
		Content:                 req.Content,
		ImageIDs:                []uuid.UUID{},
		RequiresAcknowledgement: req.RequiresAcknowledgement,
	}

	if req.FileID != nil && *req.FileID != "" {
		fileID, err := uuid.Parse(*req.FileID)
		if err != nil {
			httpx.RespondValidation(c)

			return contentsvc.LessonInput{}, false
		}

		in.FileID = &fileID
	}

	for _, raw := range req.ImageIDs {
		imageID, err := uuid.Parse(raw)
		if err != nil {
			httpx.RespondValidation(c)

			return contentsvc.LessonInput{}, false
		}

		in.ImageIDs = append(in.ImageIDs, imageID)
	}

	return in, true
}

func toNewQuiz(c *gin.Context, req quizRequest) (models.NewQuiz, bool) {
	in := models.NewQuiz{
		Title:        req.Title,
		PassingScore: req.PassingScore,
		Questions:    make([]models.NewQuestion, 0, len(req.Questions)),
	}

	for _, question := range req.Questions {
		q := models.NewQuestion{
			Text:        question.Text,
			Explanation: question.Explanation,
			Options:     make([]models.NewOption, 0, len(question.Options)),
		}

		if question.LessonID != nil && *question.LessonID != "" {
			lessonID, err := uuid.Parse(*question.LessonID)
			if err != nil {
				httpx.RespondValidation(c)

				return models.NewQuiz{}, false
			}

			q.LessonID = &lessonID
		}

		for _, option := range question.Options {
			q.Options = append(q.Options, models.NewOption{
				Text:      option.Text,
				IsCorrect: option.IsCorrect,
			})
		}

		in.Questions = append(in.Questions, q)
	}

	return in, true
}

func toModuleDTO(module models.Module) moduleDTO {
	dto := moduleDTO{
		ID:              module.ID.String(),
		Code:            module.Code,
		Title:           module.Title,
		Description:     module.Description,
		Order:           module.SortOrder,
		IsPreOnboarding: module.IsPreOnboarding,
		RequiresQuiz:    module.RequiresQuiz,
		LessonCount:     module.LessonCount,
	}

	if module.QuizID != nil {
		quizID := module.QuizID.String()
		dto.QuizID = &quizID
	}

	return dto
}

func toLessonDTO(lesson models.Lesson) lessonDTO {
	dto := lessonDTO{
		ID:                      lesson.ID.String(),
		ModuleID:                lesson.ModuleID.String(),
		Title:                   lesson.Title,
		Type:                    string(lesson.Type),
		Content:                 lesson.Content,
		ImageIDs:                make([]string, 0, len(lesson.ImageIDs)),
		Order:                   lesson.SortOrder,
		RequiresAcknowledgement: lesson.RequiresAcknowledgement,
		Version:                 lesson.Version,
		IndexStatus:             string(lesson.IndexStatus),
		IndexError:              lesson.IndexError,
		UpdatedAt:               lesson.UpdatedAt.UTC().Format(time.RFC3339),
	}

	if lesson.FileID != nil {
		fileID := lesson.FileID.String()
		dto.FileID = &fileID
	}

	for _, imageID := range lesson.ImageIDs {
		dto.ImageIDs = append(dto.ImageIDs, imageID.String())
	}

	return dto
}

func toLessonsDTO(lessons []models.Lesson) []lessonDTO {
	items := make([]lessonDTO, 0, len(lessons))
	for _, lesson := range lessons {
		items = append(items, toLessonDTO(lesson))
	}

	return items
}

func toQuizSummaryDTO(summary *models.QuizSummary) *quizSummaryDTO {
	if summary == nil {
		return nil
	}

	return &quizSummaryDTO{
		ID:            summary.ID.String(),
		Title:         summary.Title,
		PassingScore:  summary.PassingScore,
		QuestionCount: summary.QuestionCount,
		Version:       summary.Version,
	}
}

func toQuizResponse(quiz *models.Quiz) *quizResponse {
	if quiz == nil {
		return nil
	}

	response := &quizResponse{
		ID:           quiz.ID.String(),
		ModuleID:     quiz.ModuleID.String(),
		Title:        quiz.Title,
		PassingScore: quiz.PassingScore,
		Version:      quiz.Version,
		Questions:    make([]questionResponse, 0, len(quiz.Questions)),
	}

	for _, question := range quiz.Questions {
		item := questionResponse{
			ID:          question.ID.String(),
			Text:        question.Text,
			Explanation: question.Explanation,
			Options:     make([]optionResponse, 0, len(question.Options)),
		}

		if question.LessonID != nil {
			lessonID := question.LessonID.String()
			item.LessonID = &lessonID
		}

		for _, option := range question.Options {
			item.Options = append(item.Options, optionResponse{
				ID:        option.ID.String(),
				Text:      option.Text,
				IsCorrect: option.IsCorrect,
			})
		}

		response.Questions = append(response.Questions, item)
	}

	return response
}
