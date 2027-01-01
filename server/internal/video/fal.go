package video

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/toxicbishop/lorebook/server/internal/ai"
	"github.com/toxicbishop/lorebook/server/internal/memory"
)

const (
	defaultBaseURL      = "https://queue.fal.run"
	submitPath          = "/fal-ai/wan/v2.2-5b/text-to-video"
	defaultPollInterval = 4 * time.Second
	defaultPollTimeout  = 5 * time.Minute
	defaultAsyncTimeout = 6 * time.Minute
	defaultHTTPTimeout  = 30 * time.Second
	storeUpdateTimeout  = 10 * time.Second

	defaultNumFrames    = 81
	defaultResolution   = "720p"
	defaultAspectRatio  = "16:9"
	maxPromptSummaryRun = 500
	maxFallbackRunes    = 200
	maxErrorRunes       = 300
	maxResponseBytes    = 2 << 20
)

// JobStore persists terminal chapter video job outcomes.
type JobStore interface {
	CompleteVideoJob(ctx context.Context, partID, videoURL string) error
	FailVideoJob(ctx context.Context, partID, errMsg string) error
}

// ChatFunc summarizes a chapter passage into a short cinematic video prompt.
type ChatFunc func(ctx context.Context, system, user string) (string, error)

// JobInput provides the chapter prose and character context needed to render a video.
type JobInput struct {
	PartID     string
	AIText     string
	Memory     memory.StoryMemory
	Characters []string
}

// Option configures a Runner.
type Option func(*Runner)

// WithBaseURL overrides the fal.ai queue base URL (useful for testing).
func WithBaseURL(url string) Option {
	return func(r *Runner) {
		if trimmed := strings.TrimRight(strings.TrimSpace(url), "/"); trimmed != "" {
			r.baseURL = trimmed
		}
	}
}

// WithPollInterval overrides the interval between fal.ai queue status polls.
func WithPollInterval(d time.Duration) Option {
	return func(r *Runner) {
		if d > 0 {
			r.pollInterval = d
		}
	}
}

// WithTimeout overrides the fal.ai polling deadline.
func WithTimeout(d time.Duration) Option {
	return func(r *Runner) {
		if d > 0 {
			r.timeout = d
		}
	}
}

// WithHTTPClient overrides the HTTP client used for fal.ai requests.
func WithHTTPClient(c *http.Client) Option {
	return func(r *Runner) {
		if c != nil {
			r.httpClient = c
		}
	}
}

// Runner submits chapter video generation jobs to fal.ai, polls until completion, and updates JobStore.
type Runner struct {
	falKey       string
	store        JobStore
	chat         ChatFunc
	baseURL      string
	pollInterval time.Duration
	timeout      time.Duration
	httpClient   *http.Client
}

// NewRunner creates a Runner configured with default fal.ai queue settings and optional overrides.
func NewRunner(falKey string, store JobStore, chat ChatFunc, opts ...Option) *Runner {
	r := &Runner{
		falKey:       strings.TrimSpace(falKey),
		store:        store,
		chat:         chat,
		baseURL:      defaultBaseURL,
		pollInterval: defaultPollInterval,
		timeout:      defaultPollTimeout,
		httpClient:   &http.Client{Timeout: defaultHTTPTimeout},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(r)
		}
	}
	return r
}

// StartAsync launches video generation in a detached goroutine with a 6-minute timeout.
func (r *Runner) StartAsync(in JobInput) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), defaultAsyncTimeout)
		defer cancel()

		if err := r.Run(ctx, in); err != nil {
			log.Printf("video job %s failed: %v", in.PartID, err)
		}
	}()
}

// Run executes the chapter video job synchronously and persists its final state in JobStore.
func (r *Runner) Run(ctx context.Context, in JobInput) error {
	if r.falKey == "" {
		err := errors.New("FAL_KEY not configured")
		r.recordFailure(in.PartID, err.Error())
		return err
	}

	prompt := r.buildPrompt(ctx, in)

	videoURL, err := r.generateVideo(ctx, prompt)
	if err != nil {
		r.recordFailure(in.PartID, conciseError(err))
		return err
	}

	if r.store != nil {
		if err := r.store.CompleteVideoJob(ctx, in.PartID, videoURL); err != nil {
			r.recordFailure(in.PartID, conciseError(err))
			return err
		}
	}
	return nil
}

type falSubmitRequest struct {
	Prompt              string `json:"prompt"`
	NumFrames           int    `json:"num_frames"`
	Resolution          string `json:"resolution"`
	AspectRatio         string `json:"aspect_ratio"`
	EnableSafetyChecker bool   `json:"enable_safety_checker"`
}

type falSubmitResponse struct {
	RequestID   string `json:"request_id"`
	StatusURL   string `json:"status_url"`
	ResponseURL string `json:"response_url"`
}

type falStatusResponse struct {
	Status string `json:"status"`
}

type falResultResponse struct {
	Video *struct {
		URL string `json:"url"`
	} `json:"video"`
}

func (r *Runner) buildPrompt(ctx context.Context, in JobInput) string {
	if r.chat != nil && ctx.Err() == nil {
		system, user := ai.BuildVideoPrompt(in.AIText, in.Memory, in.Characters)
		if summary, err := r.chat(ctx, system, user); err == nil {
			cleaned := truncateRunes(strings.Join(strings.Fields(summary), " "), maxPromptSummaryRun)
			if cleaned != "" {
				return cleaned + " Cinematic 3D animation, photorealistic CGI, dramatic lighting, shallow depth of field, smooth camera motion."
			}
		}
	}

	fallback := truncateRunes(strings.TrimSpace(in.AIText), maxFallbackRunes)
	if fallback == "" {
		return "Cinematic 3D animation, photorealistic CGI."
	}
	return fallback + " Cinematic 3D animation, photorealistic CGI."
}

func (r *Runner) generateVideo(ctx context.Context, prompt string) (string, error) {
	submitResp, err := r.submit(ctx, prompt)
	if err != nil {
		return "", err
	}

	if err := r.pollUntilCompleted(ctx, r.resolveURL(submitResp.StatusURL)); err != nil {
		return "", err
	}

	return r.fetchResult(ctx, r.resolveURL(submitResp.ResponseURL))
}

func (r *Runner) submit(ctx context.Context, prompt string) (falSubmitResponse, error) {
	payload := falSubmitRequest{
		Prompt:              prompt,
		NumFrames:           defaultNumFrames,
		Resolution:          defaultResolution,
		AspectRatio:         defaultAspectRatio,
		EnableSafetyChecker: true,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return falSubmitResponse{}, fmt.Errorf("marshal fal.ai submit request: %w", err)
	}

	raw, statusCode, err := r.doRequest(ctx, http.MethodPost, r.baseURL+submitPath, bodyBytes)
	if err != nil {
		return falSubmitResponse{}, err
	}
	if statusCode < 200 || statusCode >= 300 {
		return falSubmitResponse{}, fmt.Errorf("fal.ai submit failed (%d)", statusCode)
	}

	var parsed falSubmitResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return falSubmitResponse{}, fmt.Errorf("decode fal.ai submit response: %w", err)
	}
	if strings.TrimSpace(parsed.StatusURL) == "" || strings.TrimSpace(parsed.ResponseURL) == "" {
		return falSubmitResponse{}, errors.New("fal.ai submit response missing status_url or response_url")
	}
	return parsed, nil
}

func (r *Runner) pollUntilCompleted(ctx context.Context, statusURL string) error {
	pollCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	for {
		timer := time.NewTimer(r.pollInterval)
		select {
		case <-pollCtx.Done():
			timer.Stop()
			if errors.Is(pollCtx.Err(), context.DeadlineExceeded) {
				return errors.New("fal.ai video generation timed out")
			}
			return fmt.Errorf("fal.ai video generation canceled: %w", pollCtx.Err())
		case <-timer.C:
		}

		raw, statusCode, err := r.doRequest(pollCtx, http.MethodGet, statusURL, nil)
		if err != nil {
			if pollCtx.Err() != nil {
				if errors.Is(pollCtx.Err(), context.DeadlineExceeded) {
					return errors.New("fal.ai video generation timed out")
				}
				return fmt.Errorf("fal.ai video generation canceled: %w", pollCtx.Err())
			}
			continue
		}
		if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
			return fmt.Errorf("fal.ai status check failed (%d)", statusCode)
		}
		if statusCode < 200 || statusCode >= 300 {
			continue
		}

		var status falStatusResponse
		if err := json.Unmarshal(raw, &status); err != nil {
			continue
		}

		switch strings.ToUpper(strings.TrimSpace(status.Status)) {
		case "COMPLETED":
			return nil
		case "FAILED":
			return errors.New("fal.ai video generation failed")
		}
	}
}

func (r *Runner) fetchResult(ctx context.Context, responseURL string) (string, error) {
	raw, statusCode, err := r.doRequest(ctx, http.MethodGet, responseURL, nil)
	if err != nil {
		return "", err
	}
	if statusCode < 200 || statusCode >= 300 {
		return "", fmt.Errorf("fal.ai result fetch failed (%d)", statusCode)
	}

	var result falResultResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("decode fal.ai result: %w", err)
	}
	if result.Video == nil || strings.TrimSpace(result.Video.URL) == "" {
		return "", errors.New("fal.ai returned no video URL")
	}
	return strings.TrimSpace(result.Video.URL), nil
}

func (r *Runner) doRequest(ctx context.Context, method, targetURL string, body []byte) ([]byte, int, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return nil, 0, fmt.Errorf("build fal.ai request: %w", err)
	}
	req.Header.Set("Authorization", "Key "+r.falKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("fal.ai request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read fal.ai response: %w", err)
	}
	return raw, resp.StatusCode, nil
}

func (r *Runner) resolveURL(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if strings.HasPrefix(trimmed, "/") {
		return r.baseURL + trimmed
	}
	return trimmed
}

func (r *Runner) recordFailure(partID, errMsg string) {
	if r.store == nil {
		return
	}
	// Use a fresh context so canceled/expired caller contexts still persist the failed state.
	failCtx, cancel := context.WithTimeout(context.Background(), storeUpdateTimeout)
	defer cancel()

	if err := r.store.FailVideoJob(failCtx, partID, errMsg); err != nil {
		log.Printf("failed to record video job failure for part %s: %v", partID, err)
	}
}

func conciseError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	if msg == "" {
		return "video generation failed"
	}
	return truncateRunes(msg, maxErrorRunes)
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
