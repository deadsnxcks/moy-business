package learning

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/internal/handler/httpx"
	"moy-business/internal/handler/middleware"
	learningsvc "moy-business/internal/service/learning"
)

type Service interface {
	Route(ctx context.Context, authCtx models.AuthContext) (learningsvc.RouteData, error)
	Progress(ctx context.Context, authCtx models.AuthContext) (learningsvc.RouteData, error)
	Lesson(ctx context.Context, authCtx models.AuthContext, lessonID uuid.UUID) (learningsvc.LessonData, error)
	Complete(ctx context.Context, authCtx models.AuthContext, lessonID uuid.UUID) (learningsvc.StepResult, error)
	Acknowledge(ctx context.Context, authCtx models.AuthContext, lessonID uuid.UUID, version int, accepted bool) (learningsvc.StepResult, error)
	Contacts(ctx context.Context) []models.Contact
	Decisions(ctx context.Context, authCtx models.AuthContext) ([]models.Decision, error)
}

type Handler struct {
	svc Service
}

func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

type nextStepDTO struct {
	Type     string  `json:"type"`
	ModuleID *string `json:"module_id,omitempty"`
	ID       *string `json:"id,omitempty"`
}

type progressDTO struct {
	CompletedSteps int     `json:"completed_steps"`
	TotalSteps     int     `json:"total_steps"`
	Percent        float64 `json:"percent"`
}

type lessonItemDTO struct {
	ID                      string `json:"id"`
	Title                   string `json:"title"`
	Type                    string `json:"type"`
	Order                   int    `json:"order"`
	Status                  string `json:"status"`
	RequiresAcknowledgement bool   `json:"requires_acknowledgement"`
}

type quizItemDTO struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	PassingScore int      `json:"passing_score"`
	BestScore    *float64 `json:"best_score"`
}

type moduleDTO struct {
	ID          string          `json:"id"`
	Code        string          `json:"code"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Order       int             `json:"order"`
	Status      string          `json:"status"`
	CycleNumber int             `json:"cycle_number"`
	Lessons     []lessonItemDTO `json:"lessons"`
	Quiz        *quizItemDTO    `json:"quiz"`
}

type reworkDTO struct {
	ModuleID    string `json:"module_id"`
	Reason      string `json:"reason"`
	CycleNumber int    `json:"cycle_number"`
	DecisionID  string `json:"decision_id"`
}

type decisionDTO struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"`
	ModuleID  *string `json:"module_id"`
	Reason    *string `json:"reason"`
	CreatedAt string  `json:"created_at"`
}

type routeResponse struct {
	EnrollmentID string       `json:"enrollment_id"`
	Title        string       `json:"title"`
	Status       string       `json:"status"`
	Progress     progressDTO  `json:"progress"`
	Modules      []moduleDTO  `json:"modules"`
	NextStep     *nextStepDTO `json:"next_step"`
	Rework       *reworkDTO   `json:"rework"`
}

type progressResponse struct {
	Status   string       `json:"status"`
	Progress progressDTO  `json:"progress"`
	NextStep *nextStepDTO `json:"next_step"`
	Rework   *reworkDTO   `json:"rework"`
}

type lessonResponse struct {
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
	Status                  string   `json:"status"`
	Acknowledged            bool     `json:"acknowledged"`
	CanComplete             bool     `json:"can_complete"`
	UpdatedAt               string   `json:"updated_at"`
}

type stepResponse struct {
	LessonID         string       `json:"lesson_id"`
	Status           string       `json:"status"`
	Progress         progressDTO  `json:"progress"`
	EnrollmentStatus string       `json:"enrollment_status"`
	NextStep         *nextStepDTO `json:"next_step"`
}

type acknowledgeRequest struct {
	DocumentVersion int  `json:"document_version" binding:"required"`
	Accepted        bool `json:"accepted"`
}

type contactDTO struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	JobTitle       string `json:"job_title"`
	Responsibility string `json:"responsibility"`
	Email          string `json:"email"`
	Phone          string `json:"phone"`
}

func (h *Handler) Route(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	data, err := h.svc.Route(c.Request.Context(), authCtx)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toRouteResponse(data))
}

func (h *Handler) Progress(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	data, err := h.svc.Progress(c.Request.Context(), authCtx)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, progressResponse{
		Status:   string(data.Status),
		Progress: toProgressDTO(data.Progress),
		NextStep: toNextStepDTO(data.NextStep),
		Rework:   toReworkDTO(data.Rework),
	})
}

func (h *Handler) Lesson(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	lessonID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	data, err := h.svc.Lesson(c.Request.Context(), authCtx, lessonID)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toLessonResponse(data))
}

func (h *Handler) Complete(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	lessonID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	result, err := h.svc.Complete(c.Request.Context(), authCtx, lessonID)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toStepResponse(result))
}

func (h *Handler) Acknowledge(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	lessonID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	var req acknowledgeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	result, err := h.svc.Acknowledge(c.Request.Context(), authCtx, lessonID, req.DocumentVersion, req.Accepted)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toStepResponse(result))
}

func (h *Handler) Contacts(c *gin.Context) {
	contacts := h.svc.Contacts(c.Request.Context())

	items := make([]contactDTO, 0, len(contacts))
	for _, contact := range contacts {
		items = append(items, contactDTO{
			ID:             contact.ID,
			Name:           contact.Name,
			JobTitle:       contact.JobTitle,
			Responsibility: contact.Responsibility,
			Email:          contact.Email,
			Phone:          contact.Phone,
		})
	}

	c.JSON(http.StatusOK, items)
}

func (h *Handler) Decisions(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	decisions, err := h.svc.Decisions(c.Request.Context(), authCtx)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	items := make([]decisionDTO, 0, len(decisions))
	for _, decision := range decisions {
		item := decisionDTO{
			ID:        decision.ID.String(),
			Type:      string(decision.Type),
			Reason:    decision.Reason,
			CreatedAt: decision.CreatedAt.UTC().Format(time.RFC3339),
		}

		if decision.ModuleID != nil {
			moduleID := decision.ModuleID.String()
			item.ModuleID = &moduleID
		}

		items = append(items, item)
	}

	c.JSON(http.StatusOK, items)
}

func toReworkDTO(rework *models.ReworkInfo) *reworkDTO {
	if rework == nil {
		return nil
	}

	return &reworkDTO{
		ModuleID:    rework.ModuleID.String(),
		Reason:      rework.Reason,
		CycleNumber: rework.CycleNumber,
		DecisionID:  rework.DecisionID.String(),
	}
}

func toRouteResponse(data learningsvc.RouteData) routeResponse {
	modules := make([]moduleDTO, 0, len(data.Modules))
	for _, module := range data.Modules {
		lessons := make([]lessonItemDTO, 0, len(module.Lessons))
		for _, lesson := range module.Lessons {
			lessons = append(lessons, lessonItemDTO{
				ID:                      lesson.Lesson.ID.String(),
				Title:                   lesson.Lesson.Title,
				Type:                    string(lesson.Lesson.Type),
				Order:                   lesson.Lesson.SortOrder,
				Status:                  string(lesson.Status),
				RequiresAcknowledgement: lesson.Lesson.RequiresAcknowledgement,
			})
		}

		var quiz *quizItemDTO
		if module.Quiz != nil {
			quiz = &quizItemDTO{
				ID:           module.Quiz.Quiz.ID.String(),
				Title:        module.Quiz.Quiz.Title,
				Status:       string(module.Quiz.Status),
				PassingScore: module.Quiz.Quiz.PassingScore,
				BestScore:    module.Quiz.BestScore,
			}
		}

		modules = append(modules, moduleDTO{
			ID:          module.Module.ID.String(),
			Code:        module.Module.Code,
			Title:       module.Module.Title,
			Description: module.Module.Description,
			Order:       module.Module.SortOrder,
			Status:      string(module.Status),
			CycleNumber: module.CycleNumber,
			Lessons:     lessons,
			Quiz:        quiz,
		})
	}

	return routeResponse{
		EnrollmentID: data.EnrollmentID.String(),
		Title:        data.Title,
		Status:       string(data.Status),
		Progress:     toProgressDTO(data.Progress),
		Modules:      modules,
		NextStep:     toNextStepDTO(data.NextStep),
		Rework:       toReworkDTO(data.Rework),
	}
}

func toProgressDTO(progress models.Progress) progressDTO {
	return progressDTO{
		CompletedSteps: progress.CompletedSteps,
		TotalSteps:     progress.TotalSteps,
		Percent:        domain.ProgressPercent(progress.CompletedSteps, progress.TotalSteps),
	}
}

func toNextStepDTO(step *domain.NextStep) *nextStepDTO {
	if step == nil {
		return nil
	}

	result := &nextStepDTO{Type: string(step.Type)}

	if step.ModuleID != nil {
		moduleID := step.ModuleID.String()
		result.ModuleID = &moduleID
	}

	if step.ID != nil {
		id := step.ID.String()
		result.ID = &id
	}

	return result
}

func toLessonResponse(data learningsvc.LessonData) lessonResponse {
	lesson := data.Lesson

	response := lessonResponse{
		ID:                      lesson.ID.String(),
		ModuleID:                lesson.ModuleID.String(),
		Title:                   lesson.Title,
		Type:                    string(lesson.Type),
		Content:                 lesson.Content,
		ImageIDs:                make([]string, 0, len(lesson.ImageIDs)),
		Order:                   lesson.SortOrder,
		RequiresAcknowledgement: lesson.RequiresAcknowledgement,
		Version:                 lesson.Version,
		Status:                  string(data.Status),
		Acknowledged:            data.Acknowledged,
		CanComplete:             data.CanComplete,
		UpdatedAt:               lesson.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}

	if lesson.FileID != nil {
		fileID := lesson.FileID.String()
		response.FileID = &fileID
	}

	for _, imageID := range lesson.ImageIDs {
		response.ImageIDs = append(response.ImageIDs, imageID.String())
	}

	return response
}

func toStepResponse(result learningsvc.StepResult) stepResponse {
	return stepResponse{
		LessonID:         result.LessonID.String(),
		Status:           string(result.Status),
		Progress:         toProgressDTO(result.Progress),
		EnrollmentStatus: string(result.EnrollmentStatus),
		NextStep:         toNextStepDTO(result.NextStep),
	}
}
