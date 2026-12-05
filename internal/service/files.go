package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
)

type FileRepository interface {
	CreateFile(ctx context.Context, in models.NewFile) (models.File, error)
	FindFileByID(ctx context.Context, id uuid.UUID) (models.File, error)
	CanEmployeeAccessFile(ctx context.Context, fileID, userID uuid.UUID, fullAccess bool) (bool, error)
}

type FileLimits struct {
	MaxPDFBytes   int64
	MaxImageBytes int64
}

type FileService struct {
	repo       FileRepository
	storageDir string
	limits     FileLimits
}

func NewFileService(repo FileRepository, storageDir string, limits FileLimits) *FileService {
	return &FileService{
		repo:       repo,
		storageDir: storageDir,
		limits:     limits,
	}
}

func (s *FileService) Save(ctx context.Context, originalName string, data []byte) (models.File, error) {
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

	return file, nil
}

func (s *FileService) Open(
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

func (s *FileService) allowed(mimeType string) (string, int64, bool) {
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
