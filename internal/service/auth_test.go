package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/pkg/token"
)

type fakeRepo struct {
	usersByEmail   map[string]models.User
	users          map[uuid.UUID]models.User
	sessions       map[string]models.Session
	invitations    map[string]models.Invitation
	enrollments    map[uuid.UUID]models.Enrollment
	revoked        map[uuid.UUID]bool
	lastTokenHash  string
	createdSession models.NewSession
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		usersByEmail: make(map[string]models.User),
		users:        make(map[uuid.UUID]models.User),
		sessions:     make(map[string]models.Session),
		invitations:  make(map[string]models.Invitation),
		enrollments:  make(map[uuid.UUID]models.Enrollment),
		revoked:      make(map[uuid.UUID]bool),
	}
}

func (f *fakeRepo) FindUserByEmail(_ context.Context, email string) (models.User, error) {
	user, ok := f.usersByEmail[email]
	if !ok {
		return models.User{}, domain.ErrNotFound
	}

	return user, nil
}

func (f *fakeRepo) FindUserByID(_ context.Context, id uuid.UUID) (models.User, error) {
	user, ok := f.users[id]
	if !ok {
		return models.User{}, domain.ErrNotFound
	}

	return user, nil
}

func (f *fakeRepo) CreateSession(_ context.Context, s models.NewSession) (models.Session, error) {
	f.createdSession = s
	f.lastTokenHash = s.TokenHash

	session := models.Session{
		ID:           uuid.New(),
		UserID:       s.UserID,
		Scope:        s.Scope,
		InvitationID: s.InvitationID,
		ExpiresAt:    s.ExpiresAt,
	}
	f.sessions[s.TokenHash] = session

	return session, nil
}

func (f *fakeRepo) FindSessionByTokenHash(_ context.Context, hash string) (models.Session, error) {
	session, ok := f.sessions[hash]
	if !ok {
		return models.Session{}, domain.ErrNotFound
	}

	if f.revoked[session.ID] {
		now := time.Now()
		session.RevokedAt = &now
	}

	return session, nil
}

func (f *fakeRepo) RevokeSession(_ context.Context, id uuid.UUID) error {
	f.revoked[id] = true

	return nil
}

func (f *fakeRepo) FindInvitationByTokenHash(_ context.Context, hash string) (models.Invitation, error) {
	invitation, ok := f.invitations[hash]
	if !ok {
		return models.Invitation{}, domain.ErrNotFound
	}

	return invitation, nil
}

func (f *fakeRepo) FindActiveEnrollmentByUserID(_ context.Context, userID uuid.UUID) (models.Enrollment, error) {
	enrollment, ok := f.enrollments[userID]
	if !ok {
		return models.Enrollment{}, domain.ErrNotFound
	}

	return enrollment, nil
}

func newTestService(repo Repository) *AuthService {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	return NewAuthService(log, repo, time.Hour)
}

func addUser(t *testing.T, repo *fakeRepo, password string) models.User {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	hashStr := string(hash)
	email := "ivanov@stell-demo.example"
	positionID := uuid.New()
	positionName := "Менеджер по закупкам"
	user := models.User{
		ID:           uuid.New(),
		FirstName:    "Иван",
		LastName:     "Иванов",
		Role:         models.RoleEmployee,
		Email:        &email,
		PasswordHash: &hashStr,
		PositionID:   &positionID,
		PositionName: &positionName,
	}

	repo.usersByEmail[email] = user
	repo.users[user.ID] = user

	return user
}

func TestLoginSuccess(t *testing.T) {
	repo := newFakeRepo()
	user := addUser(t, repo, "secret")
	svc := newTestService(repo)

	result, err := svc.Login(context.Background(), *user.Email, "secret")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	if result.Token == "" {
		t.Fatal("token is empty")
	}
	if result.Scope != models.ScopeFull {
		t.Fatalf("scope = %s, want FULL", result.Scope)
	}
	if result.User.ID != user.ID {
		t.Fatalf("user id = %s, want %s", result.User.ID, user.ID)
	}
	if repo.lastTokenHash == result.Token {
		t.Fatal("raw token must not be stored")
	}
	if repo.createdSession.TokenHash == "" {
		t.Fatal("token hash was not stored")
	}
}

func TestLoginWrongPassword(t *testing.T) {
	repo := newFakeRepo()
	user := addUser(t, repo, "secret")
	svc := newTestService(repo)

	_, err := svc.Login(context.Background(), *user.Email, "wrong")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestLoginWithoutPassword(t *testing.T) {
	repo := newFakeRepo()
	email := "nobody@stell-demo.example"
	repo.usersByEmail[email] = models.User{ID: uuid.New(), Email: &email}
	svc := newTestService(repo)

	_, err := svc.Login(context.Background(), email, "secret")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestLoginUnknownEmail(t *testing.T) {
	svc := newTestService(newFakeRepo())

	_, err := svc.Login(context.Background(), "nobody@stell-demo.example", "secret")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestInvitationLoginSuccess(t *testing.T) {
	repo := newFakeRepo()
	user := addUser(t, repo, "secret")

	raw := "invitation-token"
	invitation := models.Invitation{
		ID:        uuid.New(),
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(time.Hour),
	}
	repo.invitations[token.Hash(raw)] = invitation

	svc := newTestService(repo)

	result, err := svc.InvitationLogin(context.Background(), raw)
	if err != nil {
		t.Fatalf("invitation login: %v", err)
	}

	if result.Scope != models.ScopePreOnboarding {
		t.Fatalf("scope = %s, want PRE_ONBOARDING", result.Scope)
	}
	if repo.createdSession.InvitationID == nil || *repo.createdSession.InvitationID != invitation.ID {
		t.Fatal("session is not linked to the invitation")
	}
}

func TestInvitationLoginExpired(t *testing.T) {
	repo := newFakeRepo()
	user := addUser(t, repo, "secret")

	raw := "invitation-token"
	repo.invitations[token.Hash(raw)] = models.Invitation{
		ID:        uuid.New(),
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(-time.Minute),
	}

	svc := newTestService(repo)

	_, err := svc.InvitationLogin(context.Background(), raw)
	if !errors.Is(err, domain.ErrInvitationInvalid) {
		t.Fatalf("err = %v, want ErrInvitationInvalid", err)
	}
}

func TestInvitationLoginUsed(t *testing.T) {
	repo := newFakeRepo()
	user := addUser(t, repo, "secret")

	now := time.Now()
	raw := "invitation-token"
	repo.invitations[token.Hash(raw)] = models.Invitation{
		ID:        uuid.New(),
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(time.Hour),
		UsedAt:    &now,
	}

	svc := newTestService(repo)

	_, err := svc.InvitationLogin(context.Background(), raw)
	if !errors.Is(err, domain.ErrInvitationInvalid) {
		t.Fatalf("err = %v, want ErrInvitationInvalid", err)
	}
}

func TestAuthenticate(t *testing.T) {
	repo := newFakeRepo()
	user := addUser(t, repo, "secret")
	svc := newTestService(repo)

	result, err := svc.Login(context.Background(), *user.Email, "secret")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	authCtx, err := svc.Authenticate(context.Background(), result.Token)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}

	if authCtx.User.ID != user.ID {
		t.Fatalf("user id = %s, want %s", authCtx.User.ID, user.ID)
	}
	if authCtx.Scope != models.ScopeFull {
		t.Fatalf("scope = %s, want FULL", authCtx.Scope)
	}
}

func TestAuthenticateRevoked(t *testing.T) {
	repo := newFakeRepo()
	user := addUser(t, repo, "secret")
	svc := newTestService(repo)

	result, err := svc.Login(context.Background(), *user.Email, "secret")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	if err := svc.Logout(context.Background(), repo.sessions[repo.lastTokenHash].ID); err != nil {
		t.Fatalf("logout: %v", err)
	}

	_, err = svc.Authenticate(context.Background(), result.Token)
	if !errors.Is(err, domain.ErrSessionRevoked) {
		t.Fatalf("err = %v, want ErrSessionRevoked", err)
	}
}

func TestAuthenticateExpired(t *testing.T) {
	repo := newFakeRepo()
	user := addUser(t, repo, "secret")

	raw := "session-token"
	repo.sessions[token.Hash(raw)] = models.Session{
		ID:        uuid.New(),
		UserID:    user.ID,
		Scope:     models.ScopeFull,
		ExpiresAt: time.Now().Add(-time.Minute),
	}

	svc := newTestService(repo)

	_, err := svc.Authenticate(context.Background(), raw)
	if !errors.Is(err, domain.ErrSessionExpired) {
		t.Fatalf("err = %v, want ErrSessionExpired", err)
	}
}

func TestAuthenticateUnknownToken(t *testing.T) {
	svc := newTestService(newFakeRepo())

	_, err := svc.Authenticate(context.Background(), "unknown")
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("err = %v, want ErrUnauthorized", err)
	}
}
