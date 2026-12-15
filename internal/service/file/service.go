package file

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
)

type Repository interface {
	CreateFile(ctx context.Context, in models.NewFile) (models.File, error)
	FindFileByID(ctx context.Context, id uuid.UUID) (models.File, error)
	CanEmployeeAccessFile(ctx context.Context, fileID, userID uuid.UUID, fullAccess bool) (bool, error)
}

type Limits struct {
	MaxPDFBytes   int64
	MaxImageBytes int64
}

type Service struct {
	repo       Repository
	storageDir string
	limits     Limits
	log        *slog.Logger
}

func New(repo Repository, storageDir string, limits Limits, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}

	return &Service{
		repo:       repo,
		storageDir: storageDir,
		limits:     limits,
		log:        log,
	}
}

func (s *Service) Save(ctx context.Context, originalName string, data []byte) (models.File, error) {
	if len(data) == 0 {
		return models.File{}, domain.ErrUnsupportedFileType
	}

	mimeType := http.DetectContentType(data)

	ext, limit, ok := s.allowed(mimeType)
	if !ok {
		return models.File{}, domain.ErrUnsupportedFileType
	}

	if int64(len(data)) > limit {
		return models.File{}, domain.ErrFileTooLarge
	}

	storageKey := uuid.NewString() + ext
	path := filepath.Join(s.storageDir, storageKey)

	if err := os.MkdirAll(s.storageDir, 0o755); err != nil {
		return models.File{}, fmt.Errorf("create storage dir: %w", err)
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return models.File{}, fmt.Errorf("write file: %w", err)
	}

	sum := sha256.Sum256(data)

	file, err := s.repo.CreateFile(ctx, models.NewFile{
		StorageKey:   storageKey,
		OriginalName: filepath.Base(originalName),
		MimeType:     mimeType,
		SizeBytes:    int64(len(data)),
		Sha256:       hex.EncodeToString(sum[:]),
	})
	if err != nil {
		_ = os.Remove(path)

		return models.File{}, err
	}

	s.log.InfoContext(ctx, "file uploaded",
		slog.String("file_id", file.ID.String()),
		slog.String("mime_type", file.MimeType),
		slog.Int64("size_bytes", file.SizeBytes),
	)

	return file, nil
}

func (s *Service) Open(
	ctx context.Context,
	authCtx models.AuthContext,
	fileID uuid.UUID,
) (models.File, []byte, error) {
	file, err := s.repo.FindFileByID(ctx, fileID)
	if err != nil {
		return models.File{}, nil, err
	}

	if authCtx.User.Role != models.RoleAdmin {
		allowed, err := s.repo.CanEmployeeAccessFile(
			ctx,
			fileID,
			authCtx.User.ID,
			authCtx.Scope == models.ScopeFull,
		)
		if err != nil {
			return models.File{}, nil, err
		}

		if !allowed {
			s.log.WarnContext(ctx, "file access denied",
				slog.String("file_id", fileID.String()),
				slog.String("user_id", authCtx.User.ID.String()),
			)

			return models.File{}, nil, domain.ErrNotFound
		}
	}

	data, err := os.ReadFile(filepath.Join(s.storageDir, file.StorageKey))
	if err != nil {
		if os.IsNotExist(err) {
			return models.File{}, nil, domain.ErrNotFound
		}

		return models.File{}, nil, fmt.Errorf("read file: %w", err)
	}

	return file, data, nil
}

func (s *Service) allowed(mimeType string) (string, int64, bool) {
	switch mimeType {
	case "application/pdf":
		return ".pdf", s.limits.MaxPDFBytes, true
	case "image/jpeg":
		return ".jpg", s.limits.MaxImageBytes, true
	case "image/png":
		return ".png", s.limits.MaxImageBytes, true
	case "image/webp":
		return ".webp", s.limits.MaxImageBytes, true
	default:
		return "", 0, false
	}
}
