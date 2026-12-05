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

type EmployeeService interface {
	Create(ctx context.Context, in service.CreateEmployeeInput) (service.CreateEmployeeResult, error)
	List(ctx context.Context) ([]service.EmployeeWithProgress, error)
	ListPositions(ctx context.Context) ([]models.Position, error)
}

type EmployeeHandler struct {
	svc EmployeeService
}

func NewEmployeeHandler(svc EmployeeService) *EmployeeHandler {
	return &EmployeeHandler{svc: svc}
}

type createEmployeeRequest struct {
	FirstName  string  `json:"first_name" binding:"required"`
	LastName   string  `json:"last_name" binding:"required"`
	Patronymic *string `json:"patronymic"`
	PositionID string  `json:"position_id" binding:"required,uuid"`
}

type createEmployeeResponse struct {
	Employee            userDTO `json:"employee"`
	EnrollmentID        string  `json:"enrollment_id"`
	Status              string  `json:"status"`
	InvitationURL       string  `json:"invitation_url"`
	InvitationExpiresAt string  `json:"invitation_expires_at"`
}

type positionDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type progressDTO struct {
	CompletedSteps int     `json:"completed_steps"`
	TotalSteps     int     `json:"total_steps"`
	Percent        float64 `json:"percent"`
}

type employeeItemDTO struct {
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

func (h *EmployeeHandler) Create(c *gin.Context) {
	var req createEmployeeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondValidation(c)

		return
	}

	positionID, err := uuid.Parse(req.PositionID)
	if err != nil {
		respondValidation(c)

		return
	}

	result, err := h.svc.Create(c.Request.Context(), service.CreateEmployeeInput{
		FirstName:  req.FirstName,
		LastName:   req.LastName,
		Patronymic: req.Patronymic,
		PositionID: positionID,
	})
	if err != nil {
		respondError(c, err)

		return
	}

	c.JSON(http.StatusCreated, createEmployeeResponse{
		Employee:            toUserDTO(result.Employee.User),
		EnrollmentID:        result.Employee.Enrollment.ID.String(),
		Status:              string(result.Employee.Enrollment.Status),
		InvitationURL:       result.InvitationURL,
		InvitationExpiresAt: result.InvitationExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (h *EmployeeHandler) List(c *gin.Context) {
	employees, err := h.svc.List(c.Request.Context())
	if err != nil {
		respondError(c, err)

		return
	}

	items := make([]employeeItemDTO, 0, len(employees))
	for _, employee := range employees {
		items = append(items, toEmployeeItemDTO(employee))
	}

	c.JSON(http.StatusOK, items)
}

func (h *EmployeeHandler) ListPositions(c *gin.Context) {
	positions, err := h.svc.ListPositions(c.Request.Context())
	if err != nil {
		respondError(c, err)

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

func toEmployeeItemDTO(employee service.EmployeeWithProgress) employeeItemDTO {
	user := toUserDTO(employee.Employee.User)

	return employeeItemDTO{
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
