package employee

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
	employeesvc "moy-business/internal/service/employee"
)

type Service interface {
	Create(ctx context.Context, in employeesvc.CreateInput) (employeesvc.CreateResult, error)
	List(ctx context.Context) ([]employeesvc.WithProgress, error)
	ListPositions(ctx context.Context) ([]models.Position, error)
	ReissueInvitation(ctx context.Context, userID uuid.UUID) (employeesvc.ReissueResult, error)
}

type Handler struct {
	svc Service
}

func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

type createRequest struct {
	FirstName  string  `json:"first_name" binding:"required"`
	LastName   string  `json:"last_name" binding:"required"`
	Patronymic *string `json:"patronymic"`
	PositionID string  `json:"position_id" binding:"required,uuid"`
}

type createResponse struct {
	Employee            dto.User `json:"employee"`
	EnrollmentID        string   `json:"enrollment_id"`
	Status              string   `json:"status"`
	InvitationURL       string   `json:"invitation_url"`
	InvitationExpiresAt string   `json:"invitation_expires_at"`
}

type positionDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type reissueResponse struct {
	InvitationURL       string `json:"invitation_url"`
	InvitationExpiresAt string `json:"invitation_expires_at"`
}

type progressDTO struct {
	CompletedSteps int     `json:"completed_steps"`
	TotalSteps     int     `json:"total_steps"`
	Percent        float64 `json:"percent"`
}

type itemDTO struct {
	ID           string      `json:"id"`
	FirstName    string      `json:"first_name"`
	LastName     string      `json:"last_name"`
	Patronymic   *string     `json:"patronymic"`
	Email        *string     `json:"email"`
	PositionID   *string     `json:"position_id"`
	PositionName *string     `json:"position_name"`
	EnrollmentID string      `json:"enrollment_id"`
	Status       string      `json:"status"`
	StartedAt    string      `json:"started_at"`
	Progress     progressDTO `json:"progress"`
}

func (h *Handler) Create(c *gin.Context) {
	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	positionID, err := uuid.Parse(req.PositionID)
	if err != nil {
		httpx.RespondValidation(c)

		return
	}

	result, err := h.svc.Create(c.Request.Context(), employeesvc.CreateInput{
		FirstName:  req.FirstName,
		LastName:   req.LastName,
		Patronymic: req.Patronymic,
		PositionID: positionID,
	})
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusCreated, createResponse{
		Employee:            dto.NewUser(result.Employee.User),
		EnrollmentID:        result.Employee.Enrollment.ID.String(),
		Status:              string(result.Employee.Enrollment.Status),
		InvitationURL:       result.InvitationURL,
		InvitationExpiresAt: result.InvitationExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (h *Handler) ReissueInvitation(c *gin.Context) {
	id, ok := httpx.ParseUUIDParam(c, "id")
	if !ok {
		return
	}

	result, err := h.svc.ReissueInvitation(c.Request.Context(), id)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusCreated, reissueResponse{
		InvitationURL:       result.InvitationURL,
		InvitationExpiresAt: result.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (h *Handler) List(c *gin.Context) {
	employees, err := h.svc.List(c.Request.Context())
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	items := make([]itemDTO, 0, len(employees))
	for _, employee := range employees {
		items = append(items, toItemDTO(employee))
	}

	c.JSON(http.StatusOK, items)
}

func (h *Handler) ListPositions(c *gin.Context) {
	positions, err := h.svc.ListPositions(c.Request.Context())
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	items := make([]positionDTO, 0, len(positions))
	for _, position := range positions {
		items = append(items, positionDTO{
			ID:   position.ID.String(),
			Name: position.Name,
		})
	}

	c.JSON(http.StatusOK, items)
}

func toItemDTO(employee employeesvc.WithProgress) itemDTO {
	user := dto.NewUser(employee.Employee.User)

	return itemDTO{
		ID:           user.ID,
		FirstName:    user.FirstName,
		LastName:     user.LastName,
		Patronymic:   user.Patronymic,
		Email:        user.Email,
		PositionID:   user.PositionID,
		PositionName: user.PositionName,
		EnrollmentID: employee.Employee.Enrollment.ID.String(),
		Status:       string(employee.Employee.Enrollment.Status),
		StartedAt:    employee.Employee.Enrollment.StartedAt.UTC().Format(time.RFC3339),
		Progress: progressDTO{
			CompletedSteps: employee.Progress.CompletedSteps,
			TotalSteps:     employee.Progress.TotalSteps,
			Percent:        domain.ProgressPercent(employee.Progress.CompletedSteps, employee.Progress.TotalSteps),
		},
	}
}
