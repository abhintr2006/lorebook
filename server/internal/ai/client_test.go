package ai_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/toxicbishop/lorebook/server/internal/ai"
	"github.com/toxicbishop/lorebook/server/internal/memory"
)

func TestClientChat_SuccessAndErrors(t *testing.T) {
	t.Run("success sends expected payload and bearer header", func(t *testing.T) {
		var gotPath string
		var gotAuth string
		var gotBody struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotAuth = r.Header.Get("Authorization")
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			if err := json.Unmarshal(raw, &gotBody); err != nil {
				t.Fatalf("unmarshal body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"The lantern flickered in the archive."}}]}`))
		}))
		defer srv.Close()

		client := ai.NewClient(srv.URL+"/", "secret-key", "gemini-2.5-flash", "gemini-embedding-001", 1536, srv.Client())
		got, err := client.Chat(context.Background(), "system instruction", "user prompt")
		if err != nil {
			t.Fatalf("Chat() error = %v", err)
		}
		if got != "The lantern flickered in the archive." {
			t.Fatalf("Chat() = %q, want %q", got, "The lantern flickered in the archive.")
		}
		if gotPath != "/chat/completions" {
			t.Fatalf("path = %q, want /chat/completions", gotPath)
		}
		if gotAuth != "Bearer secret-key" {
			t.Fatalf("Authorization = %q, want %q", gotAuth, "Bearer secret-key")
		}
		if gotBody.Model != "gemini-2.5-flash" {
			t.Fatalf("model = %q, want gemini-2.5-flash", gotBody.Model)
		}
		if len(gotBody.Messages) != 2 || gotBody.Messages[0].Role != "system" || gotBody.Messages[0].Content != "system instruction" || gotBody.Messages[1].Role != "user" || gotBody.Messages[1].Content != "user prompt" {
			t.Fatalf("unexpected messages payload: %+v", gotBody.Messages)
		}
	})

	t.Run("empty api key omits authorization header", func(t *testing.T) {
		var hasAuth bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, hasAuth = r.Header["Authorization"]
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
		}))
		defer srv.Close()

		client := ai.NewClient(srv.URL, "", "llama3", "", 0, srv.Client())
		got, err := client.Chat(context.Background(), "sys", "usr")
		if err != nil {
			t.Fatalf("Chat() error = %v", err)
		}
		if got != "ok" {
			t.Fatalf("Chat() = %q, want ok", got)
		}
		if hasAuth {
			t.Fatalf("expected Authorization header to be omitted when apiKey is empty")
		}
	})

	t.Run("429 returns ErrRateLimited", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limit"}`))
		}))
		defer srv.Close()

		client := ai.NewClient(srv.URL, "k", "m", "", 0, srv.Client())
		_, err := client.Chat(context.Background(), "sys", "usr")
		if !errors.Is(err, ai.ErrRateLimited) {
			t.Fatalf("Chat() error = %v, want ErrRateLimited", err)
		}
	})

	t.Run("402 returns ErrCreditsExhausted", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusPaymentRequired)
			_, _ = w.Write([]byte(`{"error":"no credits"}`))
		}))
		defer srv.Close()

		client := ai.NewClient(srv.URL, "k", "m", "", 0, srv.Client())
		_, err := client.Chat(context.Background(), "sys", "usr")
		if !errors.Is(err, ai.ErrCreditsExhausted) {
			t.Fatalf("Chat() error = %v, want ErrCreditsExhausted", err)
		}
	})

	t.Run("empty content returns ErrEmptyResponse", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"   "}}]}`))
		}))
		defer srv.Close()

		client := ai.NewClient(srv.URL, "k", "m", "", 0, srv.Client())
		_, err := client.Chat(context.Background(), "sys", "usr")
		if !errors.Is(err, ai.ErrEmptyResponse) {
			t.Fatalf("Chat() error = %v, want ErrEmptyResponse", err)
		}
	})
}

func TestClientEmbed_TruncatesAndSendsDimensions(t *testing.T) {
	var gotPath string
	var gotBody map[string]any

	vec := make([]float32, 1536)
	for i := range vec {
		vec[i] = float32(i) * 0.001
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Fatalf("unmarshal body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"embedding": vec},
			},
		})
	}))
	defer srv.Close()

	client := ai.NewClient(srv.URL, "api-key", "gemini-2.5-flash", "gemini-embedding-001", 1536, srv.Client())
	longInput := strings.Repeat("é", 8500)
	got, err := client.Embed(context.Background(), longInput)
	if err != nil {
		t.Fatalf("Embed() error = %v", err)
	}
	if gotPath != "/embeddings" {
		t.Fatalf("path = %q, want /embeddings", gotPath)
	}
	if len(got) != 1536 {
		t.Fatalf("len(got) = %d, want 1536", len(got))
	}
	sentInput, ok := gotBody["input"].(string)
	if !ok {
		t.Fatalf("input field missing or non-string: %T", gotBody["input"])
	}
	if utf8.RuneCountInString(sentInput) != 8000 {
		t.Fatalf("sent input rune count = %d, want 8000", utf8.RuneCountInString(sentInput))
	}
	dimsVal, ok := gotBody["dimensions"].(float64)
	if !ok || int(dimsVal) != 1536 {
		t.Fatalf("dimensions = %v, want 1536", gotBody["dimensions"])
	}
}

func TestClientEmbed_OmitsDimensionsWhenNonPositive(t *testing.T) {
	var gotBody map[string]any
	vec := make([]float32, 1536)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"embedding": vec}},
		})
	}))
	defer srv.Close()

	client := ai.NewClient(srv.URL, "api-key", "chat", "embed", -1, srv.Client())
	if _, err := client.Embed(context.Background(), "hello"); err != nil {
		t.Fatalf("Embed() error = %v", err)
	}
	if _, exists := gotBody["dimensions"]; exists {
		t.Fatalf("expected dimensions to be omitted when embeddingDims <= 0, got %v", gotBody["dimensions"])
	}
}

func TestClientEmbed_DimensionMismatchReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"embedding":[0.1,0.2,0.3,0.4]}]}`))
	}))
	defer srv.Close()

	client := ai.NewClient(srv.URL, "api-key", "chat", "embed", 1536, srv.Client())
	_, err := client.Embed(context.Background(), "test input")
	if !errors.Is(err, ai.ErrEmbeddingDimension) {
		t.Fatalf("Embed() error = %v, want ErrEmbeddingDimension", err)
	}
}

func TestClientEmbed_EmptyModelReturnsDisabled(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := ai.NewClient(srv.URL, "api-key", "chat", "", 1536, srv.Client())
	_, err := client.Embed(context.Background(), "test input")
	if !errors.Is(err, ai.ErrEmbeddingDisabled) {
		t.Fatalf("Embed() error = %v, want ErrEmbeddingDisabled", err)
	}
	if called {
		t.Fatalf("expected no HTTP call when embedding model is empty")
	}
}

func TestBuildStoryPrompts_FourLayersInOrder(t *testing.T) {
	mem := memory.StoryMemory{
		Characters: []memory.Character{
			{Name: "Elena", Role: "Archivist", Appearance: "silver-streaked braid", Status: "carrying the cipher"},
		},
		Locations: []memory.Location{
			{Name: "Sunken Scriptorium", Description: "flooded vault beneath the abbey"},
		},
		Threads: []string{"Who forged the brass seal?"},
	}
	recalled := []ai.PartContext{
		{PartIndex: 2, UserInput: "Inspect the seal", AIText: "Elena traced the cracked brass crest."},
	}
	recent := []ai.PartContext{
		{PartIndex: 7, UserInput: "Descend the stairwell", AIText: "Cold water lapped at the lower steps."},
	}

	sys, usr := ai.BuildStoryPrompts("Elena found the hidden vault map.", mem, recalled, recent, "Open the iron chest.")
	if strings.TrimSpace(sys) == "" {
		t.Fatalf("system prompt must not be empty")
	}

	markers := []string{
		"Rolling Recap",
		"Story Memory",
		"Recalled Part 2",
		"Recent Part 7",
		"New Direction",
	}
	lastIdx := -1
	for _, marker := range markers {
		idx := strings.Index(usr, marker)
		if idx == -1 {
			t.Fatalf("user prompt missing %q:\n%s", marker, usr)
		}
		if idx <= lastIdx {
			t.Fatalf("marker %q appeared out of order (idx=%d <= lastIdx=%d):\n%s", marker, idx, lastIdx, usr)
		}
		lastIdx = idx
	}
}

func TestBuildMemoryUpdatePrompt_LegacyInitIncludesRecentParts(t *testing.T) {
	legacyRecent := []ai.PartContext{
		{PartIndex: 9, UserInput: "Enter the courtyard", AIText: "Chapter 9 courtyard prose."},
		{PartIndex: 10, UserInput: "Question the watchman", AIText: "Chapter 10 watchman prose."},
		{PartIndex: 11, UserInput: "Cross the bridge", AIText: "Chapter 11 bridge prose."},
		{PartIndex: 12, UserInput: "Unlock the tower", AIText: "Chapter 12 tower prose."},
	}
	newPart := ai.PartContext{
		PartIndex: 13,
		UserInput: "Read the final ledger",
		AIText:    "Chapter 13 ledger prose.",
	}

	sys, usr := ai.BuildMemoryUpdatePrompt(
		"Earlier recap",
		memory.Empty(),
		nil,
		legacyRecent,
		[]string{"Elena", "Brother Marcus"},
		newPart,
	)

	if !strings.Contains(sys, `"summary"`) || !strings.Contains(sys, `"memory"`) {
		t.Fatalf("system prompt missing JSON schema instructions:\n%s", sys)
	}
	for _, want := range []string{
		"Chapter 9 courtyard prose.",
		"Chapter 10 watchman prose.",
		"Chapter 11 bridge prose.",
		"Chapter 12 tower prose.",
		"Chapter 13 ledger prose.",
		"Elena",
		"Brother Marcus",
	} {
		if !strings.Contains(usr, want) {
			t.Fatalf("user prompt missing %q:\n%s", want, usr)
		}
	}
}

func TestBuildVideoPrompt_IncludesAppearance(t *testing.T) {
	mem := memory.StoryMemory{
		Characters: []memory.Character{
			{
				Name:       "Elena",
				Role:       "Archivist",
				Appearance: "tall woman in a rain-darkened emerald coat with a silver braid",
				Status:     "searching the ruins",
			},
		},
	}

	sys, usr := ai.BuildVideoPrompt("Elena raised the storm lantern over the flooded flagstones.", mem, []string{"Elena", "Garrick"})
	if strings.TrimSpace(sys) == "" {
		t.Fatalf("system prompt must not be empty")
	}
	if !strings.Contains(usr, "tall woman in a rain-darkened emerald coat with a silver braid") {
		t.Fatalf("video user prompt missing character appearance:\n%s", usr)
	}
	if !strings.Contains(usr, "Garrick") {
		t.Fatalf("video user prompt missing fallback character name:\n%s", usr)
	}
}

func TestBuildStoryPrompts_OmitsEmptyLayers(t *testing.T) {
	_, usr := ai.BuildStoryPrompts("", memory.Empty(), nil, nil, "Begin the expedition.")
	for _, unexpected := range []string{"Rolling Recap", "Story Memory", "Recalled", "Recent"} {
		if strings.Contains(usr, unexpected) {
			t.Fatalf("expected empty layer %q to be omitted:\n%s", unexpected, usr)
		}
	}
	if !strings.Contains(usr, "New Direction:\nBegin the expedition.") {
		t.Fatalf("expected New Direction in prompt:\n%s", usr)
	}
}

func TestBuildMemoryUpdatePrompt_AgedChaptersIncluded(t *testing.T) {
	prevMem := memory.StoryMemory{
		Characters: []memory.Character{{Name: "Elena", Role: "Archivist"}},
	}
	aged := []ai.PartContext{
		{PartIndex: 1, UserInput: "Open the gate", AIText: "Chapter 1 aged prose."},
	}
	newPart := ai.PartContext{
		PartIndex: 7, UserInput: "Light the brazier", AIText: "Chapter 7 new prose.",
	}

	_, usr := ai.BuildMemoryUpdatePrompt("Earlier recap.", prevMem, aged, nil, nil, newPart)
	if !strings.Contains(usr, "Chapter 1 aged prose.") {
		t.Fatalf("expected aged chapter in prompt:\n%s", usr)
	}
	if !strings.Contains(usr, "Chapter 7 new prose.") {
		t.Fatalf("expected new chapter in prompt:\n%s", usr)
	}
}
