package buddy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"moy-business/internal/ai"
	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
)

type fakeRepo struct {
	enrollment    models.Enrollment
	materials     []models.IndexedMaterial
	messages      []models.Message
	fullAccess    bool
	savedQuestion string
	savedAnswer   string
	savedSources  json.RawMessage
}

func (f *fakeRepo) FindActiveEnrollmentByUserID(_ context.Context, _ uuid.UUID) (models.Enrollment, error) {
	return f.enrollment, nil
}

func (f *fakeRepo) ListReadyMaterialsForUser(
	_ context.Context,
	_ uuid.UUID,
	fullAccess bool,
) ([]models.IndexedMaterial, error) {
	f.fullAccess = fullAccess

	return f.materials, nil
}

func (f *fakeRepo) ListRecentMessages(_ context.Context, _ uuid.UUID, _ int) ([]models.Message, error) {
	return f.messages, nil
}

func (f *fakeRepo) SaveMessagePair(
	_ context.Context,
	userID uuid.UUID,
	question, answer string,
	sources json.RawMessage,
) (models.Message, models.Message, error) {
	f.savedQuestion = question
	f.savedAnswer = answer
	f.savedSources = sources

	user := models.Message{
		ID: uuid.New(), UserID: userID, Role: "USER", Content: question,
		Sources: json.RawMessage("[]"), CreatedAt: time.Now(),
	}
	assistant := models.Message{
		ID: uuid.New(), UserID: userID, Role: "ASSISTANT", Content: answer,
		Sources: sources, CreatedAt: time.Now(),
	}

	return user, assistant, nil
}

type fakeAI struct {
	response ai.ChatResponse
	err      error
	called   bool
	request  ai.ChatRequest
}

func (f *fakeAI) Chat(_ context.Context, request ai.ChatRequest) (ai.ChatResponse, error) {
	f.called = true
	f.request = request

	return f.response, f.err
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func authCtx(scope models.Scope) models.AuthContext {
	return models.AuthContext{
		SessionID: uuid.New(),
		User:      models.User{ID: uuid.New(), Role: models.RoleEmployee},
		Scope:     scope,
	}
}

func TestChatNoMaterialsSkipsAI(t *testing.T) {
	repo := &fakeRepo{enrollment: models.Enrollment{ID: uuid.New()}}
	client := &fakeAI{}
	svc := New(repo, client, testLogger())

	result, err := svc.Chat(context.Background(), authCtx(models.ScopePreOnboarding), "Вопрос?")
	if err != nil {
		t.Fatalf("chat: %v", err)
	}

	if client.called {
		t.Fatal("ai must not be called without materials")
	}
	if result.Status != "NO_ANSWER" || !result.SuggestContacts {
		t.Fatalf("unexpected result: %+v", result)
	}
	if repo.savedAnswer == "" {
		t.Fatal("no-answer pair was not saved")
	}
}

func TestChatPreUsesRestrictedAllowlist(t *testing.T) {
	lessonID := uuid.New()
	repo := &fakeRepo{
		enrollment: models.Enrollment{ID: uuid.New()},
		materials:  []models.IndexedMaterial{{LessonID: lessonID, Version: 1}},
	}
	client := &fakeAI{response: ai.ChatResponse{
		Status: "ANSWERED",
		Answer: "Ответ",
		Sources: []ai.Source{{
			LessonID:      lessonID.String(),
			LessonVersion: 1,
			Title:         "NDA",
		}},
	}}
	svc := New(repo, client, testLogger())

	result, err := svc.Chat(context.Background(), authCtx(models.ScopePreOnboarding), "Вопрос?")
	if err != nil {
		t.Fatalf("chat: %v", err)
	}

	if repo.fullAccess {
		t.Fatal("PRE session must not request full access")
	}
	if len(client.request.AllowedMaterials) != 1 {
		t.Fatalf("allowlist size = %d, want 1", len(client.request.AllowedMaterials))
	}
	if result.Status != "ANSWERED" || result.SuggestContacts {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestChatDropsSourceOutsideAllowlist(t *testing.T) {
	lessonID := uuid.New()
	repo := &fakeRepo{
		enrollment: models.Enrollment{ID: uuid.New()},
		materials:  []models.IndexedMaterial{{LessonID: lessonID, Version: 1}},
	}
	client := &fakeAI{response: ai.ChatResponse{
		Status: "ANSWERED",
		Answer: "Ответ",
		Sources: []ai.Source{{
			LessonID:      uuid.New().String(),
			LessonVersion: 1,
			Title:         "Чужой материал",
		}},
	}}
	svc := New(repo, client, testLogger())

	result, err := svc.Chat(context.Background(), authCtx(models.ScopePreOnboarding), "Вопрос?")
	if err != nil {
		t.Fatalf("chat: %v", err)
	}

	if result.Status != "NO_ANSWER" || !result.SuggestContacts {
		t.Fatalf("unexpected result: %+v", result)
	}

	var sources []ai.Source
	if err := json.Unmarshal(repo.savedSources, &sources); err != nil {
		t.Fatalf("sources: %v", err)
	}
	if len(sources) != 0 {
		t.Fatalf("sources = %d, want 0", len(sources))
	}
}

func TestChatStaleVersionIsDropped(t *testing.T) {
	lessonID := uuid.New()
	repo := &fakeRepo{
		enrollment: models.Enrollment{ID: uuid.New()},
		materials:  []models.IndexedMaterial{{LessonID: lessonID, Version: 2}},
	}
	client := &fakeAI{response: ai.ChatResponse{
		Status: "ANSWERED",
		Answer: "Ответ",
		Sources: []ai.Source{{
			LessonID:      lessonID.String(),
			LessonVersion: 1,
			Title:         "Старая версия",
		}},
	}}
	svc := New(repo, client, testLogger())

	result, err := svc.Chat(context.Background(), authCtx(models.ScopePreOnboarding), "Вопрос?")
	if err != nil {
		t.Fatalf("chat: %v", err)
	}

	if result.Status != "NO_ANSWER" {
		t.Fatalf("status = %s, want NO_ANSWER", result.Status)
	}
}

func TestChatAIUnavailable(t *testing.T) {
	repo := &fakeRepo{
		enrollment: models.Enrollment{ID: uuid.New()},
		materials:  []models.IndexedMaterial{{LessonID: uuid.New(), Version: 1}},
	}
	client := &fakeAI{err: ai.ErrUnavailable}
	svc := New(repo, client, testLogger())

	_, err := svc.Chat(context.Background(), authCtx(models.ScopePreOnboarding), "Вопрос?")
	if !errors.Is(err, domain.ErrAIUnavailable) {
		t.Fatalf("err = %v, want ErrAIUnavailable", err)
	}
	if repo.savedQuestion != "" {
		t.Fatal("messages must not be saved on ai failure")
	}
}

func TestChatFullAccess(t *testing.T) {
	repo := &fakeRepo{
		enrollment: models.Enrollment{ID: uuid.New()},
		materials:  []models.IndexedMaterial{{LessonID: uuid.New(), Version: 1}},
	}
	client := &fakeAI{response: ai.ChatResponse{Status: "NO_ANSWER", Answer: "Нет ответа"}}
	svc := New(repo, client, testLogger())

	if _, err := svc.Chat(context.Background(), authCtx(models.ScopeFull), "Вопрос?"); err != nil {
		t.Fatalf("chat: %v", err)
	}

	if !repo.fullAccess {
		t.Fatal("FULL session must request full access")
	}
}

func TestChatEmptyMessage(t *testing.T) {
	svc := New(&fakeRepo{}, &fakeAI{}, testLogger())

	_, err := svc.Chat(context.Background(), authCtx(models.ScopePreOnboarding), "   ")
	if !errors.Is(err, domain.ErrEmptyMessage) {
		t.Fatalf("err = %v, want ErrEmptyMessage", err)
	}
}
