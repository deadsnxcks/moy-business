package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"moy-business/internal/domain"
)

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details"`
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}

func respondError(c *gin.Context, err error) {
	status, code, message := errorStatus(err)

	c.JSON(status, errorResponse{
		Error: errorDetail{
			Code:    code,
			Message: message,
			Details: map[string]any{},
		},
	})
}

func respondValidation(c *gin.Context) {
	c.JSON(http.StatusBadRequest, errorResponse{
		Error: errorDetail{
			Code:    "VALIDATION_ERROR",
			Message: "Некорректный запрос",
			Details: map[string]any{},
		},
	})
}

func errorStatus(err error) (int, string, string) {
	switch {
	case errors.Is(err, domain.ErrInvalidCredentials):
		return http.StatusUnauthorized, "INVALID_CREDENTIALS", "Неверный email или пароль"
	case errors.Is(err, domain.ErrInvitationInvalid):
		return http.StatusUnauthorized, "INVITATION_INVALID", "Приглашение недействительно или истекло"
	case errors.Is(err, domain.ErrSessionExpired),
		errors.Is(err, domain.ErrSessionRevoked),
		errors.Is(err, domain.ErrUnauthorized):
		return http.StatusUnauthorized, "UNAUTHORIZED", "Требуется авторизация"
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, "FORBIDDEN", "Действие запрещено"
	case errors.Is(err, domain.ErrInvalidPosition):
		return http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Должность не найдена или не настроена"
	case errors.Is(err, domain.ErrInvalidLesson):
		return http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Некорректный урок"
	case errors.Is(err, domain.ErrInvalidQuiz):
		return http.StatusUnprocessableEntity, "INVALID_QUIZ", "Некорректный тест"
	case errors.Is(err, domain.ErrUnsupportedFileType):
		return http.StatusUnsupportedMediaType, "UNSUPPORTED_FILE_TYPE", "Неподдерживаемый тип файла"
	case errors.Is(err, domain.ErrFileTooLarge):
		return http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Файл слишком большой"
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "NOT_FOUND", "Ресурс не найден"
	default:
		return http.StatusInternalServerError, "INTERNAL", "Внутренняя ошибка"
	}
}
