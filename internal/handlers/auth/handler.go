package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/internal/handlers/dto"
	"moy-business/internal/handlers/httpx"
	"moy-business/internal/handlers/middleware"
	authsvc "moy-business/internal/service/auth"
)

type Service interface {
	Login(ctx context.Context, email, password string) (authsvc.Result, error)
	InvitationLogin(ctx context.Context, token string) (authsvc.Result, error)
	Authenticate(ctx context.Context, token string) (models.AuthContext, error)
	Logout(ctx context.Context, sessionID uuid.UUID) error
}

type Handler struct {
	svc Service
}

func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type invitationRequest struct {
	Token string `json:"token" binding:"required"`
}

type authResponse struct {
	AccessToken      string   `json:"access_token"`
	TokenType        string   `json:"token_type"`
	ExpiresAt        string   `json:"expires_at"`
	Scope            string   `json:"scope"`
	User             dto.User `json:"user"`
	EnrollmentStatus *string  `json:"enrollment_status"`
}

type meResponse struct {
	Scope            string   `json:"scope"`
	User             dto.User `json:"user"`
	EnrollmentStatus *string  `json:"enrollment_status"`
}

func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	result, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toAuthResponse(result))
}

func (h *Handler) InvitationLogin(c *gin.Context) {
	var req invitationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	result, err := h.svc.InvitationLogin(c.Request.Context(), req.Token)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toAuthResponse(result))
}

func (h *Handler) Me(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	c.JSON(http.StatusOK, meResponse{
		Scope:            string(authCtx.Scope),
		User:             dto.NewUser(authCtx.User),
		EnrollmentStatus: dto.EnrollmentStatus(authCtx.Enrollment),
	})
}

func (h *Handler) Logout(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	if err := h.svc.Logout(c.Request.Context(), authCtx.SessionID); err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.Status(http.StatusNoContent)
}

func toAuthResponse(result authsvc.Result) authResponse {
	return authResponse{
		AccessToken:      result.Token,
		TokenType:        "Bearer",
		ExpiresAt:        result.ExpiresAt.UTC().Format(time.RFC3339),
		Scope:            string(result.Scope),
		User:             dto.NewUser(result.User),
		EnrollmentStatus: dto.EnrollmentStatus(result.Enrollment),
	}
}
