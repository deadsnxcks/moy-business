package admin

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/internal/handler/dto"
	"moy-business/internal/handler/httpx"
	"moy-business/internal/handler/middleware"
	adminsvc "moy-business/internal/service/admin"
	learningsvc "moy-business/internal/service/learning"
)

type Service interface {
	Employee(ctx context.Context, id uuid.UUID) (adminsvc.Details, error)
	Attempts(ctx context.Context, id uuid.UUID) ([]adminsvc.Attempt, error)
	Decide(ctx context.Context, adminID, employeeID uuid.UUID, in adminsvc.DecideInput) (adminsvc.DecideResult, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type Handler struct {
	svc Service
}

func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

type acknowledgementDTO struct {
	LessonID        string `json:"lesson_id"`
	Title           string `json:"title"`
	DocumentVersion int    `json:"document_version"`
	CycleNumber     int    `json:"cycle_number"`
	AcknowledgedAt  string `json:"acknowledged_at"`
}

type decisionDTO struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"`
	ModuleID  *string `json:"module_id"`
	Reason    *string `json:"reason"`
	AdminID   string  `json:"admin_id"`
	CreatedAt string  `json:"created_at"`
}

type routeDTO struct {
	EnrollmentID string       `json:"enrollment_id"`
	Title        string       `json:"title"`
	Status       string       `json:"status"`
	Progress     progressDTO  `json:"progress"`
	Modules      []moduleDTO  `json:"modules"`
	NextStep     *nextStepDTO `json:"next_step"`
	Rework       *reworkDTO   `json:"rework"`
}

type progressDTO struct {
	CompletedSteps int     `json:"completed_steps"`
	TotalSteps     int     `json:"total_steps"`
	Percent        float64 `json:"percent"`
}

type nextStepDTO struct {
	Type     string  `json:"type"`
	ModuleID *string `json:"module_id,omitempty"`
	ID       *string `json:"id,omitempty"`
}

type reworkDTO struct {
	ModuleID    string `json:"module_id"`
	Reason      string `json:"reason"`
	CycleNumber int    `json:"cycle_number"`
	DecisionID  string `json:"decision_id"`
}

type lessonDTO struct {
	ID                      string `json:"id"`
	Title                   string `json:"title"`
	Type                    string `json:"type"`
	Order                   int    `json:"order"`
	Status                  string `json:"status"`
	RequiresAcknowledgement bool   `json:"requires_acknowledgement"`
}

type quizDTO struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	PassingScore int      `json:"passing_score"`
	BestScore    *float64 `json:"best_score"`
}

type moduleDTO struct {
	ID          string      `json:"id"`
	Code        string      `json:"code"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Order       int         `json:"order"`
	Status      string      `json:"status"`
	CycleNumber int         `json:"cycle_number"`
	Lessons     []lessonDTO `json:"lessons"`
	Quiz        *quizDTO    `json:"quiz"`
}

type employeeResponse struct {
	Employee         dto.User             `json:"employee"`
	EnrollmentID     string               `json:"enrollment_id"`
	Status           string               `json:"status"`
	StartedAt        string               `json:"started_at"`
	Route            routeDTO             `json:"route"`
	Acknowledgements []acknowledgementDTO `json:"acknowledgements"`
	Decisions        []decisionDTO        `json:"decisions"`
}

type attemptAnswerDTO struct {
	QuestionText string `json:"question_text"`
	SelectedText string `json:"selected_text"`
	CorrectText  string `json:"correct_text"`
	IsCorrect    bool   `json:"is_correct"`
	Explanation  string `json:"explanation"`
}

type attemptDTO struct {
	ID             string             `json:"id"`
	ModuleID       string             `json:"module_id"`
	ModuleTitle    string             `json:"module_title"`
	CycleNumber    int                `json:"cycle_number"`
	QuizID         string             `json:"quiz_id"`
	QuizTitle      string             `json:"quiz_title"`
	Score          float64            `json:"score"`
	PassingScore   int                `json:"passing_score"`
	CorrectAnswers int                `json:"correct_answers"`
	TotalQuestions int                `json:"total_questions"`
	IsPassed       bool               `json:"is_passed"`
	CompletedAt    string             `json:"completed_at"`
	Answers        []attemptAnswerDTO `json:"answers"`
}

type decideRequest struct {
	Type     string  `json:"type" binding:"required,oneof=APPROVED REWORK_REQUIRED"`
	ModuleID *string `json:"module_id"`
	Reason   *string `json:"reason"`
}

type decideResponse struct {
	Decision         decisionDTO `json:"decision"`
	EnrollmentStatus string      `json:"enrollment_status"`
	Progress         progressDTO `json:"progress"`
}

func (h *Handler) Employee(c *gin.Context) {
	id, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	details, err := h.svc.Employee(c.Request.Context(), id)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	acknowledgements := make([]acknowledgementDTO, 0, len(details.Acknowledgements))
	for _, item := range details.Acknowledgements {
		acknowledgements = append(acknowledgements, acknowledgementDTO{
			LessonID:        item.LessonID.String(),
			Title:           item.Title,
			DocumentVersion: item.DocumentVersion,
			CycleNumber:     item.CycleNumber,
			AcknowledgedAt:  item.AcknowledgedAt.UTC().Format(time.RFC3339),
		})
	}

	decisions := make([]decisionDTO, 0, len(details.Decisions))
	for _, item := range details.Decisions {
		decisions = append(decisions, toDecisionDTO(item))
	}

	c.JSON(http.StatusOK, employeeResponse{
		Employee:         dto.NewUser(details.Employee),
		EnrollmentID:     details.Enrollment.ID.String(),
		Status:           string(details.Enrollment.Status),
		StartedAt:        details.Enrollment.StartedAt.UTC().Format(time.RFC3339),
		Route:            toRouteDTO(details.Route),
		Acknowledgements: acknowledgements,
		Decisions:        decisions,
	})
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.Status(http.StatusNoContent)
}

func (h *Handler) Attempts(c *gin.Context) {
	id, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	attempts, err := h.svc.Attempts(c.Request.Context(), id)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	items := make([]attemptDTO, 0, len(attempts))
	for _, attempt := range attempts {
		answers := make([]attemptAnswerDTO, 0, len(attempt.Answers))
		for _, answer := range attempt.Answers {
			answers = append(answers, attemptAnswerDTO{
				QuestionText: answer.QuestionText,
				SelectedText: answer.SelectedText,
				CorrectText:  answer.CorrectText,
				IsCorrect:    answer.IsCorrect,
				Explanation:  answer.Explanation,
			})
		}

		items = append(items, attemptDTO{
			ID:             attempt.Item.ID.String(),
			ModuleID:       attempt.Item.ModuleID.String(),
			ModuleTitle:    attempt.Item.ModuleTitle,
			CycleNumber:    attempt.Item.CycleNumber,
			QuizID:         attempt.Item.QuizID.String(),
			QuizTitle:      attempt.Item.QuizTitle,
			Score:          attempt.Item.Score,
			PassingScore:   attempt.Item.PassingScore,
			CorrectAnswers: attempt.Item.CorrectAnswers,
			TotalQuestions: attempt.Item.TotalQuestions,
			IsPassed:       attempt.Item.IsPassed,
			CompletedAt:    attempt.Item.CompletedAt.UTC().Format(time.RFC3339),
			Answers:        answers,
		})
	}

	c.JSON(http.StatusOK, items)
}

func (h *Handler) Decide(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	id, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	var req decideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	var moduleID *uuid.UUID
	if req.ModuleID != nil && *req.ModuleID != "" {
		parsed, err := uuid.Parse(*req.ModuleID)
		if err != nil {
			httpx.RespondValidation(c)

			return
		}

		moduleID = &parsed
	}

	result, err := h.svc.Decide(c.Request.Context(), authCtx.User.ID, id, adminsvc.DecideInput{
		Type:     models.DecisionType(req.Type),
		ModuleID: moduleID,
		Reason:   req.Reason,
	})
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusCreated, decideResponse{
		Decision:         toDecisionDTO(result.Decision),
		EnrollmentStatus: string(result.Status),
		Progress: progressDTO{
			CompletedSteps: result.Progress.CompletedSteps,
			TotalSteps:     result.Progress.TotalSteps,
			Percent:        domain.ProgressPercent(result.Progress.CompletedSteps, result.Progress.TotalSteps),
		},
	})
}

func toDecisionDTO(decision models.Decision) decisionDTO {
	item := decisionDTO{
		ID:        decision.ID.String(),
		Type:      string(decision.Type),
		ModuleID:  nil,
		Reason:    decision.Reason,
		AdminID:   decision.AdminID.String(),
		CreatedAt: decision.CreatedAt.UTC().Format(time.RFC3339),
	}

	if decision.ModuleID != nil {
		moduleID := decision.ModuleID.String()
		item.ModuleID = &moduleID
	}

	return item
}

func toRouteDTO(data learningsvc.RouteData) routeDTO {
	modules := make([]moduleDTO, 0, len(data.Modules))
	for _, module := range data.Modules {
		lessons := make([]lessonDTO, 0, len(module.Lessons))
		for _, lesson := range module.Lessons {
			lessons = append(lessons, lessonDTO{
				ID:                      lesson.Lesson.ID.String(),
				Title:                   lesson.Lesson.Title,
				Type:                    string(lesson.Lesson.Type),
				Order:                   lesson.Lesson.SortOrder,
				Status:                  string(lesson.Status),
				RequiresAcknowledgement: lesson.Lesson.RequiresAcknowledgement,
			})
		}

		var quiz *quizDTO
		if module.Quiz != nil {
			quiz = &quizDTO{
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

	result := routeDTO{
		EnrollmentID: data.EnrollmentID.String(),
		Title:        data.Title,
		Status:       string(data.Status),
		Progress: progressDTO{
			CompletedSteps: data.Progress.CompletedSteps,
			TotalSteps:     data.Progress.TotalSteps,
			Percent:        domain.ProgressPercent(data.Progress.CompletedSteps, data.Progress.TotalSteps),
		},
		Modules:  modules,
		NextStep: nil,
	}

	if data.NextStep != nil {
		next := nextStepDTO{Type: string(data.NextStep.Type)}

		if data.NextStep.ModuleID != nil {
			moduleID := data.NextStep.ModuleID.String()
			next.ModuleID = &moduleID
		}

		if data.NextStep.ID != nil {
			id := data.NextStep.ID.String()
			next.ID = &id
		}

		result.NextStep = &next
	}

	if data.Rework != nil {
		result.Rework = &reworkDTO{
			ModuleID:    data.Rework.ModuleID.String(),
			Reason:      data.Rework.Reason,
			CycleNumber: data.Rework.CycleNumber,
			DecisionID:  data.Rework.DecisionID.String(),
		}
	}

	return result
}
