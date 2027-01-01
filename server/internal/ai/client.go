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
)

const (
	defaultHTTPTimeout    = 60 * time.Second
	maxEmbeddingRunes     = 8000
	requiredEmbeddingDims = 1536
	maxResponseBytes      = 10 << 20
	maxErrorSnippetRunes  = 300
)

var (
	// ErrRateLimited indicates the upstream AI provider returned HTTP 429.
	ErrRateLimited = errors.New("ai rate limit exceeded")
	// ErrCreditsExhausted indicates the upstream AI provider returned HTTP 402.
	ErrCreditsExhausted = errors.New("ai credits exhausted")
	// ErrEmptyResponse indicates the AI provider returned no choices/data or blank text.
	ErrEmptyResponse = errors.New("empty response from ai")
	// ErrEmbeddingDisabled indicates embedding generation is disabled because no embedding model is configured.
	ErrEmbeddingDisabled = errors.New("ai embedding is disabled")
	// ErrEmbeddingDimension indicates the returned embedding vector length does not match 1536.
	ErrEmbeddingDimension = errors.New("unexpected embedding dimension")
)

// Client calls an OpenAI-compatible chat completions and embeddings API.
type Client struct {
	baseURL        string
	apiKey         string
	chatModel      string
	embeddingModel string
	embeddingDims  int
	httpClient     *http.Client
}

// NewClient constructs an OpenAI-compatible AI client.
func NewClient(baseURL, apiKey, chatModel, embeddingModel string, embeddingDims int, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return &Client{
		baseURL:        strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		apiKey:         strings.TrimSpace(apiKey),
		chatModel:      strings.TrimSpace(chatModel),
		embeddingModel: strings.TrimSpace(embeddingModel),
		embeddingDims:  embeddingDims,
		httpClient:     httpClient,
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

type embedRequest struct {
	Model      string `json:"model"`
	Input      string `json:"input"`
	Dimensions int    `json:"dimensions,omitempty"`
}

type embedResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

// Chat sends a system and user prompt to /chat/completions and returns the trimmed assistant text.
func (c *Client) Chat(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	if c.chatModel == "" {
		return "", errors.New("ai chat model is not configured")
	}

	messages := make([]chatMessage, 0, 2)
	if strings.TrimSpace(systemPrompt) != "" {
		messages = append(messages, chatMessage{Role: "system", Content: systemPrompt})
	}
	messages = append(messages, chatMessage{Role: "user", Content: userPrompt})

	raw, err := c.doPost(ctx, "/chat/completions", chatRequest{
		Model:    c.chatModel,
		Messages: messages,
	})
	if err != nil {
		return "", err
	}

	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("decode chat response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", ErrEmptyResponse
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return "", ErrEmptyResponse
	}
	return content, nil
}

// Embed sends input (truncated safely to 8000 runes) to /embeddings and verifies a 1536-dim vector.
func (c *Client) Embed(ctx context.Context, input string) ([]float32, error) {
	if c.embeddingModel == "" {
		return nil, ErrEmbeddingDisabled
	}

	reqBody := embedRequest{
		Model: c.embeddingModel,
		Input: truncateRunes(input, maxEmbeddingRunes),
	}
	if c.embeddingDims > 0 {
		reqBody.Dimensions = c.embeddingDims
	}

	raw, err := c.doPost(ctx, "/embeddings", reqBody)
	if err != nil {
		return nil, err
	}

	var parsed embedResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode embedding response: %w", err)
	}
	if len(parsed.Data) == 0 {
		return nil, ErrEmptyResponse
	}

	vec := parsed.Data[0].Embedding
	if len(vec) != requiredEmbeddingDims {
		return nil, fmt.Errorf("%w: got %d, want %d", ErrEmbeddingDimension, len(vec), requiredEmbeddingDims)
	}
	return vec, nil
}

func (c *Client) doPost(ctx context.Context, path string, payload any) ([]byte, error) {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request %s: %w", path, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("build request %s: %w", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ai request %s failed: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read response %s: %w", path, err)
	}

	switch resp.StatusCode {
	case http.StatusTooManyRequests:
		return nil, ErrRateLimited
	case http.StatusPaymentRequired:
		return nil, ErrCreditsExhausted
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := truncateRunes(strings.TrimSpace(string(raw)), maxErrorSnippetRunes)
		if snippet == "" {
			return nil, fmt.Errorf("ai request %s returned status %d", path, resp.StatusCode)
		}
		return nil, fmt.Errorf("ai request %s returned status %d: %s", path, resp.StatusCode, snippet)
	}

	return raw, nil
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	count := 0
	for idx := range s {
		if count == maxRunes {
			return s[:idx]
		}
		count++
	}
	return s
}
