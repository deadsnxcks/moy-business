package quiz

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
	quizsvc "moy-business/internal/service/quiz"
)

type Service interface {
	Start(ctx context.Context, authCtx models.AuthContext, quizID uuid.UUID) (quizsvc.StartResult, error)
	Answer(ctx context.Context, authCtx models.AuthContext, attemptID, questionID, optionID uuid.UUID) (quizsvc.Feedback, error)
	Complete(ctx context.Context, authCtx models.AuthContext, attemptID uuid.UUID) (quizsvc.Result, error)
	Result(ctx context.Context, authCtx models.AuthContext, attemptID uuid.UUID) (quizsvc.Result, error)
}

type Handler struct {
	svc Service
}

func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

type optionDTO struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type questionDTO struct {
	ID      string      `json:"id"`
	Number  int         `json:"number"`
	Text    string      `json:"text"`
	Options []optionDTO `json:"options"`
}

type startResponse struct {
	AttemptID      string      `json:"attempt_id"`
	QuizID         string      `json:"quiz_id"`
	TotalQuestions int         `json:"total_questions"`
	PassingScore   int         `json:"passing_score"`
	Question       questionDTO `json:"question"`
}

type answerRequest struct {
	QuestionID string `json:"question_id" binding:"required,uuid"`
	OptionID   string `json:"option_id" binding:"required,uuid"`
}

type answerResponse struct {
	QuestionID          string       `json:"question_id"`
	IsCorrect           bool         `json:"is_correct"`
	CorrectOptionID     string       `json:"correct_option_id"`
	Explanation         string       `json:"explanation"`
	RecommendedLessonID *string      `json:"recommended_lesson_id"`
	AnsweredCount       int          `json:"answered_count"`
	TotalQuestions      int          `json:"total_questions"`
	NextQuestion        *questionDTO `json:"next_question"`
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

type resultResponse struct {
	AttemptID            string       `json:"attempt_id"`
	QuizID               string       `json:"quiz_id"`
	CorrectAnswers       int          `json:"correct_answers"`
	TotalQuestions       int          `json:"total_questions"`
	Score                float64      `json:"score"`
	PassingScore         int          `json:"passing_score"`
	IsPassed             bool         `json:"is_passed"`
	RecommendedLessonIDs []string     `json:"recommended_lesson_ids"`
	CompletedAt          string       `json:"completed_at"`
	Progress             progressDTO  `json:"progress"`
	EnrollmentStatus     string       `json:"enrollment_status"`
	NextStep             *nextStepDTO `json:"next_step"`
}

func (h *Handler) Start(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	quizID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	result, err := h.svc.Start(c.Request.Context(), authCtx, quizID)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusCreated, startResponse{
		AttemptID:      result.AttemptID.String(),
		QuizID:         result.QuizID.String(),
		TotalQuestions: result.TotalQuestions,
		PassingScore:   result.PassingScore,
		Question:       toQuestionDTO(result.Question),
	})
}

func (h *Handler) Answer(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	attemptID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	var req answerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	questionID, err := uuid.Parse(req.QuestionID)
	if err != nil {
		httpx.RespondValidation(c)

		return
	}

	optionID, err := uuid.Parse(req.OptionID)
	if err != nil {
		httpx.RespondValidation(c)

		return
	}

	feedback, err := h.svc.Answer(c.Request.Context(), authCtx, attemptID, questionID, optionID)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	response := answerResponse{
		QuestionID:      feedback.QuestionID.String(),
		IsCorrect:       feedback.IsCorrect,
		CorrectOptionID: feedback.CorrectOptionID.String(),
		Explanation:     feedback.Explanation,
		AnsweredCount:   feedback.AnsweredCount,
		TotalQuestions:  feedback.TotalQuestions,
	}

	if feedback.RecommendedLessonID != nil {
		lessonID := feedback.RecommendedLessonID.String()
		response.RecommendedLessonID = &lessonID
	}

	if feedback.NextQuestion != nil {
		next := toQuestionDTO(*feedback.NextQuestion)
		response.NextQuestion = &next
	}

	c.JSON(http.StatusOK, response)
}

func (h *Handler) Complete(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	attemptID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	result, err := h.svc.Complete(c.Request.Context(), authCtx, attemptID)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toResultResponse(result))
}

func (h *Handler) Result(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	attemptID, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	result, err := h.svc.Result(c.Request.Context(), authCtx, attemptID)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toResultResponse(result))
}

func toQuestionDTO(question quizsvc.Question) questionDTO {
	options := make([]optionDTO, 0, len(question.Options))
	for _, option := range question.Options {
		options = append(options, optionDTO{ID: option.ID.String(), Text: option.Text})
	}

	return questionDTO{
		ID:      question.ID.String(),
		Number:  question.Number,
		Text:    question.Text,
		Options: options,
	}
}

func toResultResponse(result quizsvc.Result) resultResponse {
	recommended := make([]string, 0, len(result.RecommendedLessonIDs))
	for _, lessonID := range result.RecommendedLessonIDs {
		recommended = append(recommended, lessonID.String())
	}

	response := resultResponse{
		AttemptID:            result.AttemptID.String(),
		QuizID:               result.QuizID.String(),
		CorrectAnswers:       result.CorrectAnswers,
		TotalQuestions:       result.TotalQuestions,
		Score:                result.Score,
		PassingScore:         result.PassingScore,
		IsPassed:             result.IsPassed,
		RecommendedLessonIDs: recommended,
		CompletedAt:          result.CompletedAt.UTC().Format(time.RFC3339),
		Progress: progressDTO{
			CompletedSteps: result.Progress.CompletedSteps,
			TotalSteps:     result.Progress.TotalSteps,
			Percent:        domain.ProgressPercent(result.Progress.CompletedSteps, result.Progress.TotalSteps),
		},
		EnrollmentStatus: string(result.EnrollmentStatus),
	}

	if result.NextStep != nil {
		next := nextStepDTO{Type: string(result.NextStep.Type)}

		if result.NextStep.ModuleID != nil {
			moduleID := result.NextStep.ModuleID.String()
			next.ModuleID = &moduleID
		}

		if result.NextStep.ID != nil {
			id := result.NextStep.ID.String()
			next.ID = &id
		}

		response.NextStep = &next
	}

	return response
}
