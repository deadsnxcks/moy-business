package dto

import (
	"moy-business/internal/domain/models"
)

type User struct {
	ID           string  `json:"id"`
	FirstName    string  `json:"first_name"`
	LastName     string  `json:"last_name"`
	Patronymic   *string `json:"patronymic"`
	Role         string  `json:"role"`
	Email        *string `json:"email"`
	PositionID   *string `json:"position_id"`
	PositionName *string `json:"position_name"`
}

func NewUser(user models.User) User {
	result := User{
		ID:         user.ID.String(),
		FirstName:  user.FirstName,
		LastName:   user.LastName,
		Patronymic: user.Patronymic,
		Role:       string(user.Role),
		Email:      user.Email,
	}

	if user.PositionID != nil {
		positionID := user.PositionID.String()
		result.PositionID = &positionID
	}

	if user.PositionName != nil {
		result.PositionName = user.PositionName
	}

	return result
}

func EnrollmentStatus(enrollment *models.Enrollment) *string {
	if enrollment == nil {
		return nil
	}

	status := string(enrollment.Status)

	return &status
}
