package onboarding

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/internal/handler/httpx"
	"moy-business/internal/handler/middleware"
	learningsvc "moy-business/internal/service/learning"
)

type Service interface {
	Access(ctx context.Context, authCtx models.AuthContext) (learningsvc.AccessData, error)
	Credentials(ctx context.Context, authCtx models.AuthContext) (learningsvc.Credentials, error)
}

type Handler struct {
	svc Service
}

func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

type requirementsDTO struct {
	LessonsCompleted      bool `json:"lessons_completed"`
	DocumentsAcknowledged bool `json:"documents_acknowledged"`
	IntroQuizPassed       bool `json:"intro_quiz_passed"`
}

type resourceDTO struct {
	Code   string `json:"code"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

type accessResponse struct {
	Eligible          bool            `json:"eligible"`
	CredentialsIssued bool            `json:"credentials_issued"`
	Requirements      requirementsDTO `json:"requirements"`
	Resources         []resourceDTO   `json:"resources"`
}

type credentialsResponse struct {
	Email             string `json:"email"`
	TemporaryPassword string `json:"temporary_password"`
	CredentialsIssued bool   `json:"credentials_issued"`
	Status            string `json:"status"`
}

func (h *Handler) Access(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	data, err := h.svc.Access(c.Request.Context(), authCtx)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	resources := make([]resourceDTO, 0, len(data.Resources))
	for _, resource := range data.Resources {
		resources = append(resources, resourceDTO{
			Code:   resource.Code,
			Title:  resource.Title,
			Status: resource.Status,
		})
	}

	c.JSON(http.StatusOK, accessResponse{
		Eligible:          data.Eligible,
		CredentialsIssued: data.CredentialsIssued,
		Requirements: requirementsDTO{
			LessonsCompleted:      data.Requirements.LessonsCompleted,
			DocumentsAcknowledged: data.Requirements.DocumentsAcknowledged,
			IntroQuizPassed:       data.Requirements.IntroQuizPassed,
		},
		Resources: resources,
	})
}

func (h *Handler) Credentials(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	result, err := h.svc.Credentials(c.Request.Context(), authCtx)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusCreated, credentialsResponse{
		Email:             result.Email,
		TemporaryPassword: result.Password,
		CredentialsIssued: true,
		Status:            string(models.EnrollmentInProgress),
	})
}
