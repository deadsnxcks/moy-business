package employee

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
)

type fakeEmployeeRepo struct {
	positions    []models.Position
	routes       map[uuid.UUID]models.Route
	employees    []models.EmployeeListItem
	progress     map[uuid.UUID]models.Progress
	users        map[uuid.UUID]models.User
	lastNew      models.NewEmployee
	createCalled bool
	revoked      bool
}

func newFakeEmployeeRepo() *fakeEmployeeRepo {
	return &fakeEmployeeRepo{
		routes:   make(map[uuid.UUID]models.Route),
		progress: make(map[uuid.UUID]models.Progress),
		users:    make(map[uuid.UUID]models.User),
	}
}

func (f *fakeEmployeeRepo) FindPositionByID(_ context.Context, id uuid.UUID) (models.Position, error) {
	for _, p := range f.positions {
		if p.ID == id {
			return p, nil
		}
	}

	return models.Position{}, domain.ErrNotFound
}

func (f *fakeEmployeeRepo) ListPositions(_ context.Context) ([]models.Position, error) {
	return f.positions, nil
}

func (f *fakeEmployeeRepo) CreateEmployee(_ context.Context, in models.NewEmployee) (models.EmployeeCreated, error) {
	f.lastNew = in
	f.createCalled = true

	route, ok := f.routes[in.PositionID]
	if !ok {
		return models.EmployeeCreated{}, domain.ErrNotFound
	}

	return models.EmployeeCreated{
		User: models.User{
			ID:         uuid.New(),
			FirstName:  in.FirstName,
			LastName:   in.LastName,
			Role:       models.RoleEmployee,
			PositionID: &in.PositionID,
		},
		Enrollment: models.Enrollment{
			ID:        uuid.New(),
			UserID:    uuid.New(),
			RouteID:   route.ID,
			Status:    models.EnrollmentPreOnboarding,
			StartedAt: time.Now(),
		},
		Invitation: models.Invitation{
			ID:        uuid.New(),
			ExpiresAt: in.InvitationExpiresAt,
		},
	}, nil
}

func (f *fakeEmployeeRepo) ListEmployees(_ context.Context) ([]models.EmployeeListItem, error) {
	return f.employees, nil
}

func (f *fakeEmployeeRepo) EmployeeProgress(_ context.Context, enrollmentID uuid.UUID) (models.Progress, error) {
	return f.progress[enrollmentID], nil
}

func (f *fakeEmployeeRepo) FindUserWithPosition(_ context.Context, id uuid.UUID) (models.User, error) {
	user, ok := f.users[id]
	if !ok {
		return models.User{}, domain.ErrNotFound
	}

	return user, nil
}

func (f *fakeEmployeeRepo) ReplaceInvitation(
	_ context.Context,
	userID uuid.UUID,
	_ string,
	expiresAt time.Time,
) (models.Invitation, error) {
	f.revoked = true

	return models.Invitation{
		ID:        uuid.New(),
		UserID:    userID,
		ExpiresAt: expiresAt,
	}, nil
}

func newTestEmployeeService(repo Repository) *Service {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	return New(log, repo, "http://localhost:5173/", time.Hour)
}

func TestCreateEmployee(t *testing.T) {
	repo := newFakeEmployeeRepo()
	positionID := uuid.New()
	repo.positions = []models.Position{{ID: positionID, Name: "Менеджер по закупкам"}}
	repo.routes[positionID] = models.Route{ID: uuid.New(), PositionID: positionID}
	svc := newTestEmployeeService(repo)

	result, err := svc.Create(context.Background(), CreateInput{
		FirstName:  "Иван",
		LastName:   "Иванов",
		PositionID: positionID,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if result.InvitationToken == "" {
		t.Fatal("invitation token is empty")
	}
	if repo.lastNew.InvitationTokenHash == "" || repo.lastNew.InvitationTokenHash == result.InvitationToken {
		t.Fatal("raw token must not be stored")
	}
	if result.InvitationURL != "http://localhost:5173/invite/"+result.InvitationToken {
		t.Fatalf("unexpected url: %s", result.InvitationURL)
	}
	if result.Employee.Enrollment.Status != models.EnrollmentPreOnboarding {
		t.Fatalf("status = %s, want PRE_ONBOARDING", result.Employee.Enrollment.Status)
	}
}

func TestCreateEmployeeUnknownPosition(t *testing.T) {
	svc := newTestEmployeeService(newFakeEmployeeRepo())

	_, err := svc.Create(context.Background(), CreateInput{
		FirstName:  "Иван",
		LastName:   "Иванов",
		PositionID: uuid.New(),
	})
	if !errors.Is(err, domain.ErrInvalidPosition) {
		t.Fatalf("err = %v, want ErrInvalidPosition", err)
	}
}

func TestListEmployeesWithProgress(t *testing.T) {
	repo := newFakeEmployeeRepo()
	enrollmentID := uuid.New()
	repo.employees = []models.EmployeeListItem{{
		User: models.User{
			ID:        uuid.New(),
			FirstName: "Иван",
			LastName:  "Иванов",
			Role:      models.RoleEmployee,
		},
		Enrollment: models.Enrollment{
			ID:        enrollmentID,
			UserID:    uuid.New(),
			Status:    models.EnrollmentInProgress,
			StartedAt: time.Now(),
		},
	}}
	repo.progress[enrollmentID] = models.Progress{CompletedSteps: 4, TotalSteps: 20}
	svc := newTestEmployeeService(repo)

	result, err := svc.List(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("len = %d, want 1", len(result))
	}
	if result[0].Progress.CompletedSteps != 4 || result[0].Progress.TotalSteps != 20 {
		t.Fatalf("unexpected progress: %+v", result[0].Progress)
	}
}

func TestReissueInvitation(t *testing.T) {
	repo := newFakeEmployeeRepo()
	userID := uuid.New()
	repo.users[userID] = models.User{ID: userID, Role: models.RoleEmployee}
	svc := newTestEmployeeService(repo)

	result, err := svc.ReissueInvitation(context.Background(), userID)
	if err != nil {
		t.Fatalf("reissue: %v", err)
	}

	if result.InvitationURL == "" {
		t.Fatal("invitation url is empty")
	}
	if !repo.revoked {
		t.Fatal("old invitations must be revoked")
	}
}

func TestReissueInvitationRejectsIssuedAccount(t *testing.T) {
	repo := newFakeEmployeeRepo()
	userID := uuid.New()
	email := "petrov@stell-demo.example"
	repo.users[userID] = models.User{ID: userID, Email: &email}
	svc := newTestEmployeeService(repo)

	_, err := svc.ReissueInvitation(context.Background(), userID)
	if !errors.Is(err, domain.ErrAccountAlreadyIssued) {
		t.Fatalf("err = %v, want ErrAccountAlreadyIssued", err)
	}
	if repo.revoked {
		t.Fatal("invitations must not be touched for issued account")
	}
}

func TestReissueInvitationUnknownUser(t *testing.T) {
	svc := newTestEmployeeService(newFakeEmployeeRepo())

	_, err := svc.ReissueInvitation(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
