package video_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/toxicbishop/lorebook/server/internal/memory"
	"github.com/toxicbishop/lorebook/server/internal/video"
)

type fakeJobStore struct {
	mu             sync.Mutex
	completedID    string
	completedURL   string
	completedCalls int
	failedID       string
	failedMsg      string
	failedCalls    int
	failCtxErr     error
	done           chan struct{}
	once           sync.Once
}

func newFakeJobStore() *fakeJobStore {
	return &fakeJobStore{
		done: make(chan struct{}),
	}
}

func (f *fakeJobStore) CompleteVideoJob(ctx context.Context, partID, videoURL string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.completedCalls++
	f.completedID = partID
	f.completedURL = videoURL
	f.once.Do(func() { close(f.done) })
	return nil
}

func (f *fakeJobStore) FailVideoJob(ctx context.Context, partID, errMsg string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failedCalls++
	f.failedID = partID
	f.failedMsg = errMsg
	f.failCtxErr = ctx.Err()
	f.once.Do(func() { close(f.done) })
	return nil
}

func TestRunner_MissingFalKeyMarksFailed(t *testing.T) {
	store := newFakeJobStore()
	runner := video.NewRunner("", store, nil)

	err := runner.Run(context.Background(), video.JobInput{
		PartID: "part-1",
		AIText: "A lantern swung over the misty dock.",
	})
	if err == nil {
		t.Fatal("expected error when FAL_KEY is missing, got nil")
	}
	if store.failedCalls != 1 {
		t.Fatalf("FailVideoJob calls = %d, want 1", store.failedCalls)
	}
	if store.failedID != "part-1" {
		t.Fatalf("failed partID = %q, want part-1", store.failedID)
	}
	if store.failedMsg != "FAL_KEY not configured" {
		t.Fatalf("failed msg = %q, want %q", store.failedMsg, "FAL_KEY not configured")
	}
	if store.completedCalls != 0 {
		t.Fatalf("CompleteVideoJob calls = %d, want 0", store.completedCalls)
	}
}

func TestRunner_HappyPathCompletesVideo(t *testing.T) {
	var statusPolls atomic.Int32
	var gotSubmitPath string
	var gotSubmitAuth string
	var gotStatusAuth string
	var gotResultAuth string
	var gotPayload struct {
		Prompt              string `json:"prompt"`
		NumFrames           int    `json:"num_frames"`
		Resolution          string `json:"resolution"`
		AspectRatio         string `json:"aspect_ratio"`
		EnableSafetyChecker bool   `json:"enable_safety_checker"`
	}

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/fal-ai/wan/v2.2-5b/text-to-video":
			gotSubmitPath = r.URL.Path
			gotSubmitAuth = r.Header.Get("Authorization")
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read submit body: %v", err)
			}
			if err := json.Unmarshal(raw, &gotPayload); err != nil {
				t.Fatalf("unmarshal submit body: %v", err)
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"request_id":   "req-123",
				"status_url":   srv.URL + "/status/req-123",
				"response_url": srv.URL + "/response/req-123",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/status/req-123":
			gotStatusAuth = r.Header.Get("Authorization")
			if statusPolls.Add(1) == 1 {
				_, _ = w.Write([]byte(`{"status":"IN_PROGRESS"}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"COMPLETED"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/response/req-123":
			gotResultAuth = r.Header.Get("Authorization")
			_, _ = w.Write([]byte(`{"video":{"url":"https://cdn.example/v.mp4"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	store := newFakeJobStore()
	var gotSystem, gotUser string
	chat := func(ctx context.Context, system, user string) (string, error) {
		gotSystem = system
		gotUser = user
		return "Wide tracking shot of Lyra holding a brass lantern on a rain-slicked pier at dusk.", nil
	}

	runner := video.NewRunner(
		"fal-secret-key",
		store,
		chat,
		video.WithBaseURL(srv.URL),
		video.WithPollInterval(time.Millisecond),
		video.WithTimeout(time.Second),
		video.WithHTTPClient(srv.Client()),
	)

	err := runner.Run(context.Background(), video.JobInput{
		PartID: "part-42",
		AIText: "Lyra stepped onto the wet timber of the harbor pier.",
		Memory: memory.StoryMemory{
			Characters: []memory.Character{
				{Name: "Lyra", Appearance: "cobalt cloak, silver hair"},
			},
		},
		Characters: []string{"Lyra", "Dorian"},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if gotSystem == "" || !strings.Contains(gotUser, "Lyra (cobalt cloak, silver hair)") || !strings.Contains(gotUser, "Dorian") {
		t.Fatalf("unexpected prompt inputs: system=%q user=%q", gotSystem, gotUser)
	}
	if gotSubmitPath != "/fal-ai/wan/v2.2-5b/text-to-video" {
		t.Fatalf("submit path = %q", gotSubmitPath)
	}
	if gotSubmitAuth != "Key fal-secret-key" || gotStatusAuth != "Key fal-secret-key" || gotResultAuth != "Key fal-secret-key" {
		t.Fatalf("unexpected auth headers: submit=%q status=%q result=%q", gotSubmitAuth, gotStatusAuth, gotResultAuth)
	}
	if !strings.Contains(gotPayload.Prompt, "Wide tracking shot of Lyra holding a brass lantern") {
		t.Fatalf("unexpected video prompt: %q", gotPayload.Prompt)
	}
	if gotPayload.NumFrames != 81 || gotPayload.Resolution != "720p" || gotPayload.AspectRatio != "16:9" || !gotPayload.EnableSafetyChecker {
		t.Fatalf("unexpected fal submit parameters: %+v", gotPayload)
	}
	if statusPolls.Load() != 2 {
		t.Fatalf("status polls = %d, want 2", statusPolls.Load())
	}
	if store.completedCalls != 1 || store.completedID != "part-42" || store.completedURL != "https://cdn.example/v.mp4" {
		t.Fatalf("unexpected completed store state: calls=%d id=%q url=%q", store.completedCalls, store.completedID, store.completedURL)
	}
	if store.failedCalls != 0 {
		t.Fatalf("unexpected FailVideoJob calls: %d (%s)", store.failedCalls, store.failedMsg)
	}
}

func TestRunner_ChatFailureFallsBackToTruncatedPrompt(t *testing.T) {
	longText := strings.Repeat("A", 350) + "TAIL_SHOULD_BE_TRUNCATED"

	testCases := []struct {
		name string
		chat video.ChatFunc
	}{
		{
			name: "chat error",
			chat: func(ctx context.Context, system, user string) (string, error) {
				return "", errors.New("ai upstream unavailable")
			},
		},
		{
			name: "nil chat func",
			chat: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var gotPrompt string
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/fal-ai/wan/v2.2-5b/text-to-video":
					var body struct {
						Prompt string `json:"prompt"`
					}
					_ = json.NewDecoder(r.Body).Decode(&body)
					gotPrompt = body.Prompt
					_ = json.NewEncoder(w).Encode(map[string]string{
						"request_id":   "req-fb",
						"status_url":   srv.URL + "/status",
						"response_url": srv.URL + "/response",
					})
				case "/status":
					_, _ = w.Write([]byte(`{"status":"COMPLETED"}`))
				case "/response":
					_, _ = w.Write([]byte(`{"video":{"url":"https://cdn.example/fallback.mp4"}}`))
				}
			}))
			defer srv.Close()

			store := newFakeJobStore()
			runner := video.NewRunner(
				"fal-key",
				store,
				tc.chat,
				video.WithBaseURL(srv.URL),
				video.WithPollInterval(time.Millisecond),
				video.WithTimeout(time.Second),
				video.WithHTTPClient(srv.Client()),
			)

			err := runner.Run(context.Background(), video.JobInput{
				PartID: "part-fb",
				AIText: longText,
			})
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if strings.Contains(gotPrompt, "TAIL_SHOULD_BE_TRUNCATED") {
				t.Fatalf("expected AIText to be truncated in fallback prompt, got %q", gotPrompt)
			}
			if !strings.HasPrefix(gotPrompt, strings.Repeat("A", 200)) {
				t.Fatalf("expected fallback prompt to start with truncated AIText, got %q", gotPrompt)
			}
			if utf8.RuneCountInString(gotPrompt) >= utf8.RuneCountInString(longText) {
				t.Fatalf("expected fallback prompt to be shorter than full AIText")
			}
			if store.completedURL != "https://cdn.example/fallback.mp4" {
				t.Fatalf("completed URL = %q, want fallback.mp4", store.completedURL)
			}
		})
	}
}

func TestRunner_FalFailureMarksFailed(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/fal-ai/wan/v2.2-5b/text-to-video":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"request_id":   "req-fail",
				"status_url":   srv.URL + "/status",
				"response_url": srv.URL + "/response",
			})
		case "/status":
			_, _ = w.Write([]byte(`{"status":"FAILED"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	store := newFakeJobStore()
	runner := video.NewRunner(
		"fal-key",
		store,
		nil,
		video.WithBaseURL(srv.URL),
		video.WithPollInterval(time.Millisecond),
		video.WithTimeout(time.Second),
		video.WithHTTPClient(srv.Client()),
	)

	err := runner.Run(context.Background(), video.JobInput{
		PartID: "part-fail",
		AIText: "Thunder cracked above the spire.",
	})
	if err == nil {
		t.Fatal("expected error when fal.ai status returns FAILED")
	}
	if store.failedCalls != 1 || store.failedID != "part-fail" {
		t.Fatalf("expected FailVideoJob for part-fail, got calls=%d id=%q", store.failedCalls, store.failedID)
	}
	if !strings.Contains(strings.ToLower(store.failedMsg), "failed") {
		t.Fatalf("unexpected failedMsg = %q", store.failedMsg)
	}
	if store.completedCalls != 0 {
		t.Fatalf("unexpected CompleteVideoJob calls: %d", store.completedCalls)
	}
}

func TestRunner_CanceledContextStillRecordsFailureWithFreshContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	store := newFakeJobStore()
	runner := video.NewRunner(
		"fal-key",
		store,
		nil,
		video.WithBaseURL(srv.URL),
		video.WithPollInterval(time.Millisecond),
		video.WithTimeout(time.Second),
		video.WithHTTPClient(srv.Client()),
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := runner.Run(ctx, video.JobInput{
		PartID: "part-canceled",
		AIText: "Snow fell over the courtyard.",
	})
	if err == nil {
		t.Fatal("expected error for canceled context")
	}
	if store.failedCalls != 1 {
		t.Fatalf("FailVideoJob calls = %d, want 1", store.failedCalls)
	}
	if store.failCtxErr != nil {
		t.Fatalf("expected FailVideoJob to receive a fresh non-canceled context, got ctx.Err()=%v", store.failCtxErr)
	}
}

func TestRunner_PollTimeoutMarksFailed(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/fal-ai/wan/v2.2-5b/text-to-video":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"request_id":   "req-timeout",
				"status_url":   srv.URL + "/status",
				"response_url": srv.URL + "/response",
			})
		case "/status":
			_, _ = w.Write([]byte(`{"status":"IN_PROGRESS"}`))
		}
	}))
	defer srv.Close()

	store := newFakeJobStore()
	runner := video.NewRunner(
		"fal-key",
		store,
		nil,
		video.WithBaseURL(srv.URL),
		video.WithPollInterval(5*time.Millisecond),
		video.WithTimeout(20*time.Millisecond),
		video.WithHTTPClient(srv.Client()),
	)

	err := runner.Run(context.Background(), video.JobInput{
		PartID: "part-timeout",
		AIText: "The hourglass emptied slowly.",
	})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if store.failedCalls != 1 || !strings.Contains(strings.ToLower(store.failedMsg), "timed out") {
		t.Fatalf("expected timeout failure recorded, got calls=%d msg=%q", store.failedCalls, store.failedMsg)
	}
}

func TestRunner_StartAsyncCompletesInBackground(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/fal-ai/wan/v2.2-5b/text-to-video":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"request_id":   "req-async",
				"status_url":   srv.URL + "/status",
				"response_url": srv.URL + "/response",
			})
		case "/status":
			_, _ = w.Write([]byte(`{"status":"COMPLETED"}`))
		case "/response":
			_, _ = w.Write([]byte(`{"video":{"url":"https://cdn.example/async.mp4"}}`))
		}
	}))
	defer srv.Close()

	store := newFakeJobStore()
	runner := video.NewRunner(
		"fal-key",
		store,
		nil,
		video.WithBaseURL(srv.URL),
		video.WithPollInterval(time.Millisecond),
		video.WithTimeout(time.Second),
		video.WithHTTPClient(srv.Client()),
	)

	runner.StartAsync(video.JobInput{
		PartID: "part-async",
		AIText: "Starlight reflected across the obsidian lake.",
	})

	select {
	case <-store.done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for StartAsync to finish")
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if store.completedCalls != 1 || store.completedURL != "https://cdn.example/async.mp4" {
		t.Fatalf("unexpected async result: calls=%d url=%q failCalls=%d failMsg=%q", store.completedCalls, store.completedURL, store.failedCalls, store.failedMsg)
	}
}
