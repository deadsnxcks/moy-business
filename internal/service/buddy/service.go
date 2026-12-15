package buddy

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"moy-business/internal/ai"
	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/pkg/logger/sl"
)

const (
	historyLimit = 10
	noAnswerText = "В учебных материалах нет подтверждённого ответа на этот вопрос. Уточните у ответственного сотрудника — контакты есть в справочнике."
)

type Repository interface {
	FindActiveEnrollmentByUserID(ctx context.Context, userID uuid.UUID) (models.Enrollment, error)
	ListReadyMaterialsForUser(ctx context.Context, enrollmentID uuid.UUID, fullAccess bool) ([]models.IndexedMaterial, error)
	ListRecentMessages(ctx context.Context, userID uuid.UUID, limit int) ([]models.Message, error)
	SaveMessagePair(
		ctx context.Context,
		userID uuid.UUID,
		question, answer string,
		sources json.RawMessage,
	) (models.Message, models.Message, error)
}

type AIClient interface {
	Chat(ctx context.Context, request ai.ChatRequest) (ai.ChatResponse, error)
}

type Service struct {
	repo Repository
	ai   AIClient
	log  *slog.Logger
}

type ChatResult struct {
	UserMessage      models.Message
	AssistantMessage models.Message
	Status           string
	SuggestContacts  bool
}

func New(repo Repository, client AIClient, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}

	return &Service{repo: repo, ai: client, log: log}
}

func (s *Service) Chat(ctx context.Context, authCtx models.AuthContext, content string) (ChatResult, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return ChatResult{}, domain.ErrEmptyMessage
	}

	enrollment, err := s.repo.FindActiveEnrollmentByUserID(ctx, authCtx.User.ID)
	if err != nil {
		return ChatResult{}, err
	}

	materials, err := s.repo.ListReadyMaterialsForUser(
		ctx,
		enrollment.ID,
		authCtx.Scope == models.ScopeFull,
	)
	if err != nil {
		return ChatResult{}, err
	}

	if len(materials) == 0 {
		s.log.InfoContext(ctx, "buddy chat: no allowed materials",
			slog.String("user_id", authCtx.User.ID.String()),
		)

		return s.noAnswer(ctx, authCtx.User.ID, content)
	}

	allowed := make([]ai.AllowedMaterial, 0, len(materials))
	allowedSet := make(map[string]int, len(materials))

	for _, material := range materials {
		allowed = append(allowed, ai.AllowedMaterial{
			LessonID: material.LessonID.String(),
			Version:  material.Version,
		})
		allowedSet[material.LessonID.String()] = material.Version
	}

	history, err := s.history(ctx, authCtx.User.ID)
	if err != nil {
		return ChatResult{}, err
	}

	response, err := s.ai.Chat(ctx, ai.ChatRequest{
		Question:         content,
		History:          history,
		AllowedMaterials: allowed,
		Language:         "ru",
	})
	if err != nil {
		s.log.WarnContext(ctx, "buddy chat failed",
			slog.String("user_id", authCtx.User.ID.String()),
			sl.Err(err),
		)

		if errors.Is(err, ai.ErrUnavailable) {
			return ChatResult{}, domain.ErrAIUnavailable
		}

		return ChatResult{}, domain.ErrAIUpstream
	}

	validSources := make([]ai.Source, 0, len(response.Sources))
	for _, source := range response.Sources {
		version, ok := allowedSet[source.LessonID]
		if !ok || version != source.LessonVersion {
			continue
		}

		validSources = append(validSources, source)
	}

	status := response.Status
	if status != "NO_ANSWER" && len(validSources) == 0 {
		status = "NO_ANSWER"
	}

	if status != "ANSWERED" && status != "NO_ANSWER" {
		status = "NO_ANSWER"
	}

	answer := strings.TrimSpace(response.Answer)
	if status == "NO_ANSWER" {
		if answer == "" {
			answer = noAnswerText
		}

		validSources = nil
	}

	rawSources, err := json.Marshal(validSources)
	if err != nil {
		return ChatResult{}, err
	}

	userMessage, assistantMessage, err := s.repo.SaveMessagePair(
		ctx,
		authCtx.User.ID,
		content,
		answer,
		rawSources,
	)
	if err != nil {
		return ChatResult{}, err
	}

	s.log.InfoContext(ctx, "buddy chat answered",
		slog.String("user_id", authCtx.User.ID.String()),
		slog.String("status", status),
		slog.Int("allowed_materials", len(allowed)),
		slog.Int("sources", len(validSources)),
		slog.Int("history", len(history)),
	)

	return ChatResult{
		UserMessage:      userMessage,
		AssistantMessage: assistantMessage,
		Status:           status,
		SuggestContacts:  status == "NO_ANSWER",
	}, nil
}

func (s *Service) Messages(ctx context.Context, authCtx models.AuthContext) ([]models.Message, error) {
	messages, err := s.repo.ListRecentMessages(ctx, authCtx.User.ID, 100)
	if err != nil {
		return nil, err
	}

	for left, right := 0, len(messages)-1; left < right; left, right = left+1, right-1 {
		messages[left], messages[right] = messages[right], messages[left]
	}

	return messages, nil
}

func (s *Service) noAnswer(
	ctx context.Context,
	userID uuid.UUID,
	question string,
) (ChatResult, error) {
	userMessage, assistantMessage, err := s.repo.SaveMessagePair(
		ctx,
		userID,
		question,
		noAnswerText,
		json.RawMessage("[]"),
	)
	if err != nil {
		return ChatResult{}, err
	}

	return ChatResult{
		UserMessage:      userMessage,
		AssistantMessage: assistantMessage,
		Status:           "NO_ANSWER",
		SuggestContacts:  true,
	}, nil
}

func (s *Service) history(
	ctx context.Context,
	userID uuid.UUID,
) ([]ai.HistoryMessage, error) {
	messages, err := s.repo.ListRecentMessages(ctx, userID, historyLimit)
	if err != nil {
		return nil, err
	}

	history := make([]ai.HistoryMessage, 0, len(messages))
	for i := len(messages) - 1; i >= 0; i-- {
		history = append(history, ai.HistoryMessage{
			Role:    messages[i].Role,
			Content: messages[i].Content,
		})
	}

	return history, nil
}
