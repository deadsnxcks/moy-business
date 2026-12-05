package buddy

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/internal/handler/httpx"
	"moy-business/internal/handler/middleware"
	buddysvc "moy-business/internal/service/buddy"
)

type Service interface {
	Chat(ctx context.Context, authCtx models.AuthContext, content string) (buddysvc.ChatResult, error)
	Messages(ctx context.Context, authCtx models.AuthContext) ([]models.Message, error)
}

type Handler struct {
	svc Service
}

func New(svc Service) *Handler {
	return &Handler{svc: svc}
}

type messageDTO struct {
	ID        string          `json:"id"`
	Role      string          `json:"role"`
	Content   string          `json:"content"`
	Sources   json.RawMessage `json:"sources"`
	CreatedAt string          `json:"created_at"`
}

type chatRequest struct {
	Content string `json:"content" binding:"required"`
}

type chatResponse struct {
	UserMessage      messageDTO `json:"user_message"`
	AssistantMessage messageDTO `json:"assistant_message"`
	Status           string     `json:"status"`
	SuggestContacts  bool       `json:"suggest_contacts"`
}

func (h *Handler) Messages(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	messages, err := h.svc.Messages(c.Request.Context(), authCtx)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	items := make([]messageDTO, 0, len(messages))
	for _, message := range messages {
		items = append(items, toMessageDTO(message))
	}

	c.JSON(http.StatusOK, items)
}

func (h *Handler) Chat(c *gin.Context) {
	authCtx, ok := middleware.AuthContext(c)
	if !ok {
		httpx.RespondError(c, domain.ErrUnauthorized)

		return
	}

	var req chatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.RespondValidation(c)

		return
	}

	result, err := h.svc.Chat(c.Request.Context(), authCtx, req.Content)
	if err != nil {
		httpx.RespondError(c, err)

		return
	}

	c.JSON(http.StatusCreated, chatResponse{
		UserMessage:      toMessageDTO(result.UserMessage),
		AssistantMessage: toMessageDTO(result.AssistantMessage),
		Status:           result.Status,
		SuggestContacts:  result.SuggestContacts,
	})
}

func toMessageDTO(message models.Message) messageDTO {
	sources := message.Sources
	if len(sources) == 0 {
		sources = json.RawMessage("[]")
	}

	return messageDTO{
		ID:        message.ID.String(),
		Role:      message.Role,
		Content:   message.Content,
		Sources:   sources,
		CreatedAt: message.CreatedAt.UTC().Format(time.RFC3339),
	}
}
