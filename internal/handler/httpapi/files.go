package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
)

type FileService interface {
	Save(ctx context.Context, originalName string, data []byte) (models.File, error)
	Open(ctx context.Context, authCtx models.AuthContext, fileID uuid.UUID) (models.File, []byte, error)
}

type FileHandler struct {
	svc FileService
}

func NewFileHandler(svc FileService) *FileHandler {
	return &FileHandler{svc: svc}
}

type fileResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MimeType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
}

func (h *FileHandler) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 25<<20)

	header, err := c.FormFile("file")
	if err != nil {
		respondValidation(c)

		return
	}

	opened, err := header.Open()
	if err != nil {
		respondValidation(c)

		return
	}
	defer opened.Close()

	data, err := io.ReadAll(opened)
	if err != nil {
		respondValidation(c)

		return
	}

	file, err := h.svc.Save(c.Request.Context(), header.Filename, data)
	if err != nil {
		respondError(c, err)

		return
	}

	c.JSON(http.StatusCreated, fileResponse{
		ID:        file.ID.String(),
		Name:      file.OriginalName,
		MimeType:  file.MimeType,
		SizeBytes: file.SizeBytes,
	})
}

func (h *FileHandler) Get(c *gin.Context) {
	authCtx, ok := AuthContext(c)
	if !ok {
		respondError(c, domain.ErrUnauthorized)

		return
	}

	fileID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}

	file, data, err := h.svc.Open(c.Request.Context(), authCtx, fileID)
	if err != nil {
		respondError(c, err)

		return
	}

	c.Header("Content-Disposition", "inline; filename=\""+url.PathEscape(file.OriginalName)+"\"")
	c.Data(http.StatusOK, file.MimeType, data)
}
