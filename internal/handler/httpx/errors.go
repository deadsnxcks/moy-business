package httpx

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

func RespondError(c *gin.Context, err error) {
	status, code, message := errorStatus(err)

	c.JSON(status, errorResponse{
		Error: errorDetail{
			Code:    code,
			Message: message,
			Details: map[string]any{},
		},
	})
}

func RespondValidation(c *gin.Context) {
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
	case errors.Is(err, domain.ErrModuleNotEmpty):
		return http.StatusConflict, "MODULE_NOT_EMPTY", "По модулю уже есть прогресс сотрудников или история решений, удаление запрещено"
	case errors.Is(err, domain.ErrInvalidModule):
		return http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Некорректный модуль или код уже занят"
	case errors.Is(err, domain.ErrInvalidLesson):
		return http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Некорректный урок"
	case errors.Is(err, domain.ErrInvalidQuiz):
		return http.StatusUnprocessableEntity, "INVALID_QUIZ", "Некорректный тест"
	case errors.Is(err, domain.ErrModuleLocked):
		return http.StatusForbidden, "MODULE_LOCKED", "Сначала завершите предыдущий этап"
	case errors.Is(err, domain.ErrLessonRequiresAcknowledgement):
		return http.StatusConflict, "LESSON_REQUIRES_ACKNOWLEDGEMENT", "Документ нужно подтвердить"
	case errors.Is(err, domain.ErrDocumentNotAccepted):
		return http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Документ не подтверждён"
	case errors.Is(err, domain.ErrDocumentVersionChanged):
		return http.StatusConflict, "DOCUMENT_VERSION_CHANGED", "Версия документа изменилась"
	case errors.Is(err, domain.ErrAccessGateFailed):
		return http.StatusForbidden, "ACCESS_GATE_FAILED", "Условия выдачи аккаунта не выполнены"
	case errors.Is(err, domain.ErrAccountAlreadyIssued):
		return http.StatusConflict, "ACCOUNT_ALREADY_ISSUED", "Аккаунт уже выдан"
	case errors.Is(err, domain.ErrEmailTaken):
		return http.StatusConflict, "EMAIL_TAKEN", "Не удалось сгенерировать почту"
	case errors.Is(err, domain.ErrQuizAlreadyPassed):
		return http.StatusConflict, "QUIZ_ALREADY_PASSED", "Тест уже сдан"
	case errors.Is(err, domain.ErrAttemptIncomplete):
		return http.StatusConflict, "ATTEMPT_INCOMPLETE", "Попытка не завершена"
	case errors.Is(err, domain.ErrAnswerAlreadyChecked):
		return http.StatusConflict, "ANSWER_ALREADY_CHECKED", "Ответ уже проверен"
	case errors.Is(err, domain.ErrAttemptNotFound):
		return http.StatusNotFound, "NOT_FOUND", "Попытка не найдена"
	case errors.Is(err, domain.ErrEmptyMessage):
		return http.StatusBadRequest, "VALIDATION_ERROR", "Пустой вопрос"
	case errors.Is(err, domain.ErrAIUnavailable):
		return http.StatusServiceUnavailable, "AI_UNAVAILABLE", "ИИ-помощник временно недоступен"
	case errors.Is(err, domain.ErrAIUpstream):
		return http.StatusBadGateway, "AI_UPSTREAM_ERROR", "Ошибка ИИ-сервиса"
	case errors.Is(err, domain.ErrInvalidAdaptationState):
		return http.StatusConflict, "INVALID_ADAPTATION_STATE", "Действие недоступно в текущем статусе"
	case errors.Is(err, domain.ErrInvalidDecision):
		return http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Некорректное решение"
	case errors.Is(err, domain.ErrInvalidAnswer):
		return http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Некорректный ответ"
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
