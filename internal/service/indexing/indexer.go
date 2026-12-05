package indexing

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"moy-business/internal/ai"
	"moy-business/internal/domain/models"
)

type Client interface {
	Index(ctx context.Context, material ai.Material) error
	Delete(ctx context.Context, lessonID uuid.UUID) error
}

type FileRepository interface {
	FindFileByID(ctx context.Context, id uuid.UUID) (models.File, error)
}

type Indexer struct {
	client     Client
	files      FileRepository
	storageDir string
}

func New(client Client, files FileRepository, storageDir string) *Indexer {
	return &Indexer{
		client:     client,
		files:      files,
		storageDir: storageDir,
	}
}

func (i *Indexer) Index(ctx context.Context, lesson models.Lesson) error {
	material := ai.Material{
		ID:      lesson.ID,
		Version: lesson.Version,
		Title:   lesson.Title,
		Type:    string(lesson.Type),
		Content: lesson.Content,
	}

	if lesson.FileID != nil {
		file, err := i.files.FindFileByID(ctx, *lesson.FileID)
		if err != nil {
			return fmt.Errorf("load file: %w", err)
		}

		data, err := os.ReadFile(filepath.Join(i.storageDir, file.StorageKey))
		if err != nil {
			return fmt.Errorf("read file: %w", err)
		}

		encoded := base64.StdEncoding.EncodeToString(data)
		name := file.OriginalName

		material.FileName = &name
		material.FileBase64 = &encoded
	}

	return i.client.Index(ctx, material)
}

func (i *Indexer) Delete(ctx context.Context, lessonID uuid.UUID) error {
	return i.client.Delete(ctx, lessonID)
}
