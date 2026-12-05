package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/internal/service"
)

type AuthService interface {
	Login(ctx context.Context, email, password string) (service.AuthResult, error)
	InvitationLogin(ctx context.Context, token string) (service.AuthResult, error)
	Authenticate(ctx context.Context, token string) (models.AuthContext, error)
	Logout(ctx context.Context, sessionID uuid.UUID) error
}

type AuthHandler struct {
	svc AuthService
}

func NewAuthHandler(svc AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type invitationRequest struct {
	Token string `json:"token" binding:"required"`
}

type userDTO struct {
	ID           string  `json:"id"`
	FirstName    string  `json:"first_name"`
	LastName     string  `json:"last_name"`
	Patronymic   *string `json:"patronymic"`
	Role         string  `json:"role"`
	Email        *string `json:"email"`
	PositionID   *string `json:"position_id"`
	PositionName *string `json:"position_name"`
}

type authResponse struct {
	AccessToken      string  `json:"access_token"`
	TokenType        string  `json:"token_type"`
	ExpiresAt        string  `json:"expires_at"`
	Scope            string  `json:"scope"`
	User             userDTO `json:"user"`
	EnrollmentStatus *string `json:"enrollment_status"`
}

type meResponse struct {
	Scope            string  `json:"scope"`
	User             userDTO `json:"user"`
	EnrollmentStatus *string `json:"enrollment_status"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondValidation(c)

		return
	}

	result, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		respondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toAuthResponse(result))
}

func (h *AuthHandler) InvitationLogin(c *gin.Context) {
	var req invitationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondValidation(c)

		return
	}

	result, err := h.svc.InvitationLogin(c.Request.Context(), req.Token)
	if err != nil {
		respondError(c, err)

		return
	}

	c.JSON(http.StatusOK, toAuthResponse(result))
}

func (h *AuthHandler) Me(c *gin.Context) {
	authCtx, ok := AuthContext(c)
	if !ok {
		respondError(c, domain.ErrUnauthorized)

		return
	}

	c.JSON(http.StatusOK, meResponse{
		Scope:            string(authCtx.Scope),
		User:             toUserDTO(authCtx.User),
		EnrollmentStatus: enrollmentStatus(authCtx.Enrollment),
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	authCtx, ok := AuthContext(c)
	if !ok {
		respondError(c, domain.ErrUnauthorized)

		return
	}

	if err := h.svc.Logout(c.Request.Context(), authCtx.SessionID); err != nil {
		respondError(c, err)

		return
	}

	c.Status(http.StatusNoContent)
}

func toAuthResponse(result service.AuthResult) authResponse {
	return authResponse{
		AccessToken:      result.Token,
		TokenType:        "Bearer",
		ExpiresAt:        result.ExpiresAt.UTC().Format(time.RFC3339),
		Scope:            string(result.Scope),
		User:             toUserDTO(result.User),
		EnrollmentStatus: enrollmentStatus(result.Enrollment),
	}
}

func toUserDTO(user models.User) userDTO {
	dto := userDTO{
		ID:         user.ID.String(),
		FirstName:  user.FirstName,
		LastName:   user.LastName,
		Patronymic: user.Patronymic,
		Role:       string(user.Role),
		Email:      user.Email,
	}

	if user.PositionID != nil {
		positionID := user.PositionID.String()
		dto.PositionID = &positionID
	}

	if user.PositionName != nil {
		dto.PositionName = user.PositionName
	}

	return dto
}

func enrollmentStatus(enrollment *models.Enrollment) *string {
	if enrollment == nil {
		return nil
	}

	status := string(enrollment.Status)

	return &status
}
