package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrUnavailable = errors.New("ai service unavailable")
	ErrUpstream    = errors.New("ai upstream error")
)

type Client struct {
	baseURL      string
	token        string
	chatTimeout  time.Duration
	indexTimeout time.Duration
	httpClient   *http.Client
}

type Material struct {
	ID         uuid.UUID `json:"-"`
	Version    int       `json:"version"`
	Title      string    `json:"title"`
	Type       string    `json:"type"`
	Content    *string   `json:"content"`
	FileName   *string   `json:"file_name"`
	FileBase64 *string   `json:"file_base64"`
}

type indexResponse struct {
	MaterialID string `json:"material_id"`
	Version    int    `json:"version"`
	Status     string `json:"status"`
	ChunkCount int    `json:"chunk_count"`
}

type HistoryMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type AllowedMaterial struct {
	LessonID string `json:"lesson_id"`
	Version  int    `json:"version"`
}

type ChatRequest struct {
	Question         string            `json:"question"`
	History          []HistoryMessage  `json:"history"`
	AllowedMaterials []AllowedMaterial `json:"allowed_materials"`
	Language         string            `json:"language"`
}

type Source struct {
	LessonID      string  `json:"lesson_id"`
	LessonVersion int     `json:"lesson_version"`
	Title         string  `json:"title"`
	Page          *int    `json:"page"`
	Section       *string `json:"section"`
}

type ChatResponse struct {
	Status  string   `json:"status"`
	Answer  string   `json:"answer"`
	Sources []Source `json:"sources"`
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func New(baseURL, token string, chatTimeout, indexTimeout time.Duration) *Client {
	return &Client{
		baseURL:      strings.TrimRight(baseURL, "/"),
		token:        token,
		chatTimeout:  chatTimeout,
		indexTimeout: indexTimeout,
		httpClient:   &http.Client{},
	}
}

func (c *Client) Index(ctx context.Context, material Material) error {
	ctx, cancel := context.WithTimeout(ctx, c.indexTimeout)
	defer cancel()

	body, err := json.Marshal(material)
	if err != nil {
		return fmt.Errorf("marshal material: %w", err)
	}

	url := fmt.Sprintf("%s/internal/materials/%s", c.baseURL, material.ID)

	resp, err := c.do(ctx, http.MethodPut, url, body)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.decodeError(resp)
	}

	var result indexResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("decode index response: %w", ErrUpstream)
	}

	if result.Status != "READY" {
		return fmt.Errorf("index status %q: %w", result.Status, ErrUpstream)
	}

	return nil
}

func (c *Client) Delete(ctx context.Context, lessonID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, c.indexTimeout)
	defer cancel()

	url := fmt.Sprintf("%s/internal/materials/%s", c.baseURL, lessonID)

	resp, err := c.do(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.decodeError(resp)
	}

	return nil
}

func (c *Client) Chat(ctx context.Context, request ChatRequest) (ChatResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.chatTimeout)
	defer cancel()

	body, err := json.Marshal(request)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("marshal chat request: %w", err)
	}

	url := c.baseURL + "/internal/chat"

	resp, err := c.do(ctx, http.MethodPost, url, body)
	if err != nil {
		return ChatResponse{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ChatResponse{}, c.decodeError(resp)
	}

	var result ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return ChatResponse{}, fmt.Errorf("decode chat response: %w", ErrUpstream)
	}

	return result, nil
}

func (c *Client) do(ctx context.Context, method, url string, body []byte) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", ErrUpstream)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("ai request timeout: %w", ErrUnavailable)
		}

		return nil, fmt.Errorf("ai request failed: %w", ErrUnavailable)
	}

	return resp, nil
}

func (c *Client) decodeError(resp *http.Response) error {
	var body errorBody

	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err := json.Unmarshal(data, &body); err == nil {
		switch body.Error.Code {
		case "LLM_UNAVAILABLE":
			return fmt.Errorf("llm unavailable: %w", ErrUnavailable)
		case "LLM_UPSTREAM_ERROR":
			return fmt.Errorf("llm upstream: %w", ErrUpstream)
		}
	}

	if resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout {
		return fmt.Errorf("ai status %d: %w", resp.StatusCode, ErrUnavailable)
	}

	return fmt.Errorf("ai status %d: %w", resp.StatusCode, ErrUpstream)
}
