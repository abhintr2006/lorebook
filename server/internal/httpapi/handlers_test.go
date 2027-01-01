package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/toxicbishop/lorebook/server/internal/ai"
	"github.com/toxicbishop/lorebook/server/internal/auth"
	"github.com/toxicbishop/lorebook/server/internal/db"
	"github.com/toxicbishop/lorebook/server/internal/httpapi"
	"github.com/toxicbishop/lorebook/server/internal/memory"
	"github.com/toxicbishop/lorebook/server/internal/video"
)

const (
	testUserID  = "11111111-1111-1111-1111-111111111111"
	testStoryID = "22222222-2222-2222-2222-222222222222"
	testPartID  = "33333333-3333-3333-3333-333333333333"
	testToken   = "valid-token"
)

type fakeAuth struct {
	userID string
	err    error
	calls  int
}

func (f *fakeAuth) Verify(_ context.Context, token string) (string, error) {
	f.calls++
	if f.err != nil {
		return "", f.err
	}
	if token != testToken {
		return "", auth.ErrUnauthorized
	}
	return f.userID, nil
}

type fakeAI struct {
	chatFn  func(ctx context.Context, system, user string) (string, error)
	embedFn func(ctx context.Context, input string) ([]float32, error)

	chatCalls  int
	embedCalls int
	chatUsers  []string
}

func (f *fakeAI) Chat(ctx context.Context, system, user string) (string, error) {
	f.chatCalls++
	f.chatUsers = append(f.chatUsers, user)
	if f.chatFn != nil {
		return f.chatFn(ctx, system, user)
	}
	return "", errors.New("unexpected chat call")
}

func (f *fakeAI) Embed(ctx context.Context, input string) ([]float32, error) {
	f.embedCalls++
	if f.embedFn != nil {
		return f.embedFn(ctx, input)
	}
	return make([]float32, db.VectorDimension), nil
}

type fakeVideo struct {
	started []video.JobInput
}

func (f *fakeVideo) StartAsync(in video.JobInput) {
	f.started = append(f.started, in)
}

type fakeStore struct {
	listStoriesFn          func(ctx context.Context, userID string) ([]db.StorySummaryRow, error)
	getStoryFn             func(ctx context.Context, userID, storyID string) (db.StoryRecord, []db.PartRecord, int, error)
	getStoryForGenerateFn  func(ctx context.Context, userID, storyID string) (db.StoryRecord, []ai.PartContext, error)
	createStoryAndPartFn   func(ctx context.Context, userID string, storyID *string, title, userInput, aiText string, recalledParts []int) (string, db.PartRecord, error)
	updateStoryMemoryFn    func(ctx context.Context, userID, storyID, summary string, summaryThroughPart int, mem memory.StoryMemory, characters []string) error
	touchStoryUpdatedAtFn  func(ctx context.Context, userID, storyID string) error
	setStoryPublicFn       func(ctx context.Context, userID, storyID string, isPublic bool) error
	deleteStoryFn          func(ctx context.Context, userID, storyID string) error
	getPublicStoryFn       func(ctx context.Context, storyID string) (db.PublicStoryRecord, []db.PublicPartRecord, error)
	claimVideoJobFn        func(ctx context.Context, userID, partID string) (db.VideoPartInput, bool, bool, error)
	getVideoStatusFn       func(ctx context.Context, userID, partID string) (db.VideoStatusRecord, error)
	matchStoryPartsFn      func(ctx context.Context, userID, storyID string, query []float32, maxPartIndex, limit int, minSimilarity float64) ([]ai.PartContext, error)
	saveEmbeddingFn        func(ctx context.Context, userID, partID string, vec []float32) error
	listUnindexedPartsFn   func(ctx context.Context, userID, storyID, excludePartID string, limit int) ([]db.UnindexedPart, error)
	listAgedPartsFn        func(ctx context.Context, userID, storyID string, afterPart, throughPart int) ([]ai.PartContext, error)
	countIndexedPartsFn    func(ctx context.Context, userID, storyID string) (int, error)

	touchCalls  int
	updateCalls int
	saveEmbeds  int
	matchCalls  int
	backfillIds []string
}

func (f *fakeStore) ListStories(ctx context.Context, userID string) ([]db.StorySummaryRow, error) {
	if f.listStoriesFn != nil {
		return f.listStoriesFn(ctx, userID)
	}
	return []db.StorySummaryRow{}, nil
}

func (f *fakeStore) GetStory(ctx context.Context, userID, storyID string) (db.StoryRecord, []db.PartRecord, int, error) {
	if f.getStoryFn != nil {
		return f.getStoryFn(ctx, userID, storyID)
	}
	return db.StoryRecord{}, nil, 0, db.ErrNotFound
}

func (f *fakeStore) GetStoryForGenerate(ctx context.Context, userID, storyID string) (db.StoryRecord, []ai.PartContext, error) {
	if f.getStoryForGenerateFn != nil {
		return f.getStoryForGenerateFn(ctx, userID, storyID)
	}
	return db.StoryRecord{}, nil, db.ErrNotFound
}

func (f *fakeStore) CreateStoryAndPart(ctx context.Context, userID string, storyID *string, title, userInput, aiText string, recalledParts []int) (string, db.PartRecord, error) {
	if f.createStoryAndPartFn != nil {
		return f.createStoryAndPartFn(ctx, userID, storyID, title, userInput, aiText, recalledParts)
	}
	return testStoryID, db.PartRecord{
		ID:            testPartID,
		PartIndex:     1,
		UserInput:     userInput,
		AIText:        aiText,
		CreatedAt:     time.Now().UTC(),
		VideoStatus:   "pending",
		RecalledParts: recalledParts,
	}, nil
}

func (f *fakeStore) UpdateStoryMemory(ctx context.Context, userID, storyID, summary string, summaryThroughPart int, mem memory.StoryMemory, characters []string) error {
	f.updateCalls++
	if f.updateStoryMemoryFn != nil {
		return f.updateStoryMemoryFn(ctx, userID, storyID, summary, summaryThroughPart, mem, characters)
	}
	return nil
}

func (f *fakeStore) TouchStoryUpdatedAt(ctx context.Context, userID, storyID string) error {
	f.touchCalls++
	if f.touchStoryUpdatedAtFn != nil {
		return f.touchStoryUpdatedAtFn(ctx, userID, storyID)
	}
	return nil
}

func (f *fakeStore) SetStoryPublic(ctx context.Context, userID, storyID string, isPublic bool) error {
	if f.setStoryPublicFn != nil {
		return f.setStoryPublicFn(ctx, userID, storyID, isPublic)
	}
	return nil
}

func (f *fakeStore) DeleteStory(ctx context.Context, userID, storyID string) error {
	if f.deleteStoryFn != nil {
		return f.deleteStoryFn(ctx, userID, storyID)
	}
	return nil
}

func (f *fakeStore) GetPublicStory(ctx context.Context, storyID string) (db.PublicStoryRecord, []db.PublicPartRecord, error) {
	if f.getPublicStoryFn != nil {
		return f.getPublicStoryFn(ctx, storyID)
	}
	return db.PublicStoryRecord{}, nil, db.ErrNotFound
}

func (f *fakeStore) ClaimVideoJob(ctx context.Context, userID, partID string) (db.VideoPartInput, bool, bool, error) {
	if f.claimVideoJobFn != nil {
		return f.claimVideoJobFn(ctx, userID, partID)
	}
	return db.VideoPartInput{PartID: partID}, true, false, nil
}

func (f *fakeStore) GetVideoStatus(ctx context.Context, userID, partID string) (db.VideoStatusRecord, error) {
	if f.getVideoStatusFn != nil {
		return f.getVideoStatusFn(ctx, userID, partID)
	}
	return db.VideoStatusRecord{}, db.ErrNotFound
}

func (f *fakeStore) MatchStoryParts(ctx context.Context, userID, storyID string, query []float32, maxPartIndex, limit int, minSimilarity float64) ([]ai.PartContext, error) {
	f.matchCalls++
	if f.matchStoryPartsFn != nil {
		return f.matchStoryPartsFn(ctx, userID, storyID, query, maxPartIndex, limit, minSimilarity)
	}
	return []ai.PartContext{}, nil
}

func (f *fakeStore) SaveEmbedding(ctx context.Context, userID, partID string, vec []float32) error {
	f.saveEmbeds++
	f.backfillIds = append(f.backfillIds, partID)
	if f.saveEmbeddingFn != nil {
		return f.saveEmbeddingFn(ctx, userID, partID, vec)
	}
	return nil
}

func (f *fakeStore) ListUnindexedParts(ctx context.Context, userID, storyID, excludePartID string, limit int) ([]db.UnindexedPart, error) {
	if f.listUnindexedPartsFn != nil {
		return f.listUnindexedPartsFn(ctx, userID, storyID, excludePartID, limit)
	}
	return []db.UnindexedPart{}, nil
}

func (f *fakeStore) ListAgedParts(ctx context.Context, userID, storyID string, afterPart, throughPart int) ([]ai.PartContext, error) {
	if f.listAgedPartsFn != nil {
		return f.listAgedPartsFn(ctx, userID, storyID, afterPart, throughPart)
	}
	return []ai.PartContext{}, nil
}

func (f *fakeStore) CountIndexedParts(ctx context.Context, userID, storyID string) (int, error) {
	if f.countIndexedPartsFn != nil {
		return f.countIndexedPartsFn(ctx, userID, storyID)
	}
	return 1, nil
}

func newTestHandler(store *fakeStore, verifier *fakeAuth, aiClient *fakeAI, videoStarter *fakeVideo) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return httpapi.NewHandler(httpapi.Deps{
		Store:       store,
		Auth:        verifier,
		AI:          aiClient,
		Video:       videoStarter,
		CORSOrigins: []string{"http://localhost:8080"},
		Logger:      logger,
	})
}

func doRequest(h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	var buf io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		buf = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestHealthz(t *testing.T) {
	h := newTestHandler(&fakeStore{}, &fakeAuth{userID: testUserID}, &fakeAI{}, &fakeVideo{})
	rr := doRequest(h, http.MethodGet, "/healthz", "", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if got["ok"] != true {
		t.Fatalf("body = %v, want ok=true", got)
	}
}

func TestPrivateRoutes_RequireAuth(t *testing.T) {
	routes := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/stories", nil},
		{http.MethodPost, "/api/stories/generate", map[string]any{"storyId": nil, "userInput": "hello"}},
		{http.MethodGet, "/api/stories/" + testStoryID, nil},
		{http.MethodPatch, "/api/stories/" + testStoryID + "/visibility", map[string]any{"isPublic": true}},
		{http.MethodDelete, "/api/stories/" + testStoryID, nil},
		{http.MethodPost, "/api/parts/" + testPartID + "/video", nil},
		{http.MethodGet, "/api/parts/" + testPartID + "/video", nil},
	}

	h := newTestHandler(&fakeStore{}, &fakeAuth{userID: testUserID}, &fakeAI{}, &fakeVideo{})

	for _, rt := range routes {
		for _, tok := range []string{"", "bad-token"} {
			rr := doRequest(h, rt.method, rt.path, tok, rt.body)
			if rr.Code != http.StatusUnauthorized {
				t.Errorf("%s %s (token=%q): status = %d, want 401; body=%s", rt.method, rt.path, tok, rr.Code, rr.Body.String())
			}
		}
	}
}

func TestGenerateHandler_NewStoryCreatesAndUpdatesMemory(t *testing.T) {
	store := &fakeStore{
		countIndexedPartsFn: func(_ context.Context, userID, storyID string) (int, error) {
			if userID != testUserID || storyID != testStoryID {
				t.Fatalf("unexpected count args: %s %s", userID, storyID)
			}
			return 1, nil
		},
	}
	var createdTitle string
	var createdRecalled []int
	store.createStoryAndPartFn = func(_ context.Context, userID string, storyID *string, title, userInput, aiText string, recalledParts []int) (string, db.PartRecord, error) {
		if userID != testUserID {
			t.Fatalf("userID = %q, want %q", userID, testUserID)
		}
		if storyID != nil {
			t.Fatalf("storyID = %v, want nil", *storyID)
		}
		createdTitle = title
		createdRecalled = recalledParts
		return testStoryID, db.PartRecord{
			ID:            testPartID,
			PartIndex:     1,
			UserInput:     userInput,
			AIText:        aiText,
			CreatedAt:     time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC),
			VideoStatus:   "pending",
			RecalledParts: recalledParts,
		}, nil
	}

	var savedMem memory.StoryMemory
	var savedChars []string
	var savedSummary string
	var savedThrough int
	store.updateStoryMemoryFn = func(_ context.Context, userID, storyID, summary string, through int, mem memory.StoryMemory, chars []string) error {
		savedSummary = summary
		savedThrough = through
		savedMem = mem
		savedChars = chars
		return nil
	}

	callIdx := 0
	aiClient := &fakeAI{
		chatFn: func(_ context.Context, _, _ string) (string, error) {
			callIdx++
			if callIdx == 1 {
				return "Mara stepped onto the glass bridge as the harbor fog parted.", nil
			}
			return `{"summary":"ignored because no aged parts","memory":{"characters":[{"name":"Mara","role":"protagonist","appearance":"coat","status":"alert"}],"locations":[{"name":"Glass Bridge","description":"above fog"}],"threads":["Find the compass"]}}`, nil
		},
	}

	h := newTestHandler(store, &fakeAuth{userID: testUserID}, aiClient, &fakeVideo{})
	longInput := "Mara crosses the glass bridge at dawn carrying a brass lantern into the mist"
	rr := doRequest(h, http.MethodPost, "/api/stories/generate", testToken, map[string]any{
		"storyId":   nil,
		"userInput": longInput,
	})

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}

	if len([]rune(createdTitle)) != 60 {
		t.Fatalf("title rune length = %d, want 60 (%q)", len([]rune(createdTitle)), createdTitle)
	}
	if len(createdRecalled) != 0 {
		t.Fatalf("recalled = %v, want empty", createdRecalled)
	}
	if store.saveEmbeds != 1 {
		t.Fatalf("saveEmbeds = %d, want 1", store.saveEmbeds)
	}
	if store.updateCalls != 1 {
		t.Fatalf("updateCalls = %d, want 1", store.updateCalls)
	}
	if savedSummary != "" || savedThrough != 0 {
		t.Fatalf("summary/through = %q/%d, want empty/0 when no aged parts", savedSummary, savedThrough)
	}
	if len(savedMem.Characters) != 1 || savedMem.Characters[0].Name != "Mara" {
		t.Fatalf("savedMem.Characters = %+v", savedMem.Characters)
	}
	if len(savedChars) != 1 || savedChars[0] != "Mara" {
		t.Fatalf("savedChars = %v, want [Mara]", savedChars)
	}

	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	for _, key := range []string{"storyId", "part", "characters", "summary", "summaryThroughPart", "memory", "indexedCount"} {
		if _, ok := got[key]; !ok {
			t.Errorf("missing expected key %q in response: %v", key, got)
		}
	}
	if got["storyId"] != testStoryID {
		t.Errorf("storyId = %v, want %s", got["storyId"], testStoryID)
	}
	if int(got["indexedCount"].(float64)) != 1 {
		t.Errorf("indexedCount = %v, want 1", got["indexedCount"])
	}
}

func TestGenerateHandler_EmbeddingFailureStillSavesChapter(t *testing.T) {
	store := &fakeStore{
		countIndexedPartsFn: func(_ context.Context, _, _ string) (int, error) {
			return 0, nil
		},
	}
	var gotRecalled []int
	store.createStoryAndPartFn = func(_ context.Context, _ string, _ *string, _, userInput, aiText string, recalledParts []int) (string, db.PartRecord, error) {
		gotRecalled = recalledParts
		return testStoryID, db.PartRecord{
			ID:            testPartID,
			PartIndex:     1,
			UserInput:     userInput,
			AIText:        aiText,
			CreatedAt:     time.Now().UTC(),
			VideoStatus:   "pending",
			RecalledParts: recalledParts,
		}, nil
	}

	callIdx := 0
	aiClient := &fakeAI{
		chatFn: func(_ context.Context, _, _ string) (string, error) {
			callIdx++
			if callIdx == 1 {
				return "The tower bell rang once.", nil
			}
			return `{"summary":"","memory":{"characters":[],"locations":[],"threads":[]}}`, nil
		},
		embedFn: func(_ context.Context, _ string) ([]float32, error) {
			return nil, errors.New("embedding service down")
		},
	}

	h := newTestHandler(store, &fakeAuth{userID: testUserID}, aiClient, &fakeVideo{})
	rr := doRequest(h, http.MethodPost, "/api/stories/generate", testToken, map[string]any{
		"storyId":   nil,
		"userInput": "Ring the tower bell",
	})

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	if store.saveEmbeds != 0 {
		t.Fatalf("saveEmbeds = %d, want 0", store.saveEmbeds)
	}
	if len(gotRecalled) != 0 {
		t.Fatalf("recalled = %v, want empty", gotRecalled)
	}

	var got struct {
		Part struct {
			AIText        string `json:"ai_text"`
			RecalledParts []int  `json:"recalled_parts"`
		} `json:"part"`
		IndexedCount int `json:"indexedCount"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Part.AIText != "The tower bell rang once." {
		t.Fatalf("ai_text = %q", got.Part.AIText)
	}
	if len(got.Part.RecalledParts) != 0 {
		t.Fatalf("recalled_parts = %v, want empty", got.Part.RecalledParts)
	}
}

func TestGenerateHandler_InvalidMemoryJSONPreservesPriorMemory(t *testing.T) {
	priorMem := memory.StoryMemory{
		Characters: []memory.Character{{Name: "Eli", Role: "archivist", Appearance: "spectacles", Status: "calm"}},
		Locations:  []memory.Location{{Name: "Vault", Description: "subterranean library"}},
		Threads:    []string{"Decode the ledger"},
	}
	sid := testStoryID
	store := &fakeStore{
		getStoryForGenerateFn: func(_ context.Context, userID, storyID string) (db.StoryRecord, []ai.PartContext, error) {
			if userID != testUserID || storyID != sid {
				t.Fatalf("unexpected story lookup: %s %s", userID, storyID)
			}
			return db.StoryRecord{
				ID:                 sid,
				Title:              "The Vault",
				Characters:         []string{"Eli"},
				Summary:            "Eli entered the vault.",
				SummaryThroughPart: 1,
				Memory:             priorMem,
			}, []ai.PartContext{{PartIndex: 2, UserInput: "Open door", AIText: "Door opened."}}, nil
		},
		createStoryAndPartFn: func(_ context.Context, _ string, _ *string, _, userInput, aiText string, recalledParts []int) (string, db.PartRecord, error) {
			return sid, db.PartRecord{
				ID:            testPartID,
				PartIndex:     3,
				UserInput:     userInput,
				AIText:        aiText,
				CreatedAt:     time.Now().UTC(),
				VideoStatus:   "pending",
				RecalledParts: recalledParts,
			}, nil
		},
	}

	callIdx := 0
	aiClient := &fakeAI{
		chatFn: func(_ context.Context, _, _ string) (string, error) {
			callIdx++
			if callIdx == 1 {
				return "A hidden staircase spiraled downward.", nil
			}
			return "not valid json at all {{{", nil
		},
	}

	h := newTestHandler(store, &fakeAuth{userID: testUserID}, aiClient, &fakeVideo{})
	rr := doRequest(h, http.MethodPost, "/api/stories/generate", testToken, map[string]any{
		"storyId":   sid,
		"userInput": "Descend further",
	})

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	if store.updateCalls != 0 {
		t.Fatalf("updateCalls = %d, want 0", store.updateCalls)
	}
	if store.touchCalls != 1 {
		t.Fatalf("touchCalls = %d, want 1", store.touchCalls)
	}

	var got struct {
		Summary            string             `json:"summary"`
		SummaryThroughPart int                `json:"summaryThroughPart"`
		Characters         []string           `json:"characters"`
		Memory             memory.StoryMemory `json:"memory"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Summary != "Eli entered the vault." || got.SummaryThroughPart != 1 {
		t.Fatalf("summary/through = %q/%d, want preserved", got.Summary, got.SummaryThroughPart)
	}
	if len(got.Characters) != 1 || got.Characters[0] != "Eli" {
		t.Fatalf("characters = %v, want [Eli]", got.Characters)
	}
	if len(got.Memory.Characters) != 1 || got.Memory.Characters[0].Name != "Eli" {
		t.Fatalf("memory.characters = %+v, want Eli preserved", got.Memory.Characters)
	}
	if len(got.Memory.Locations) != 1 || got.Memory.Locations[0].Name != "Vault" {
		t.Fatalf("memory.locations = %+v, want Vault preserved", got.Memory.Locations)
	}
	if len(got.Memory.Threads) != 1 || got.Memory.Threads[0] != "Decode the ledger" {
		t.Fatalf("memory.threads = %v, want preserved", got.Memory.Threads)
	}
}

func TestStartVideoHandler_AlreadyProcessingSkipsDuplicate(t *testing.T) {
	store := &fakeStore{
		claimVideoJobFn: func(_ context.Context, userID, partID string) (db.VideoPartInput, bool, bool, error) {
			if userID != testUserID || partID != testPartID {
				t.Fatalf("unexpected claim args: %s %s", userID, partID)
			}
			return db.VideoPartInput{PartID: partID}, false, false, nil
		},
	}
	vid := &fakeVideo{}
	h := newTestHandler(store, &fakeAuth{userID: testUserID}, &fakeAI{}, vid)

	rr := doRequest(h, http.MethodPost, "/api/parts/"+testPartID+"/video", testToken, nil)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body=%s", rr.Code, rr.Body.String())
	}
	if len(vid.started) != 0 {
		t.Fatalf("StartAsync called %d times, want 0", len(vid.started))
	}

	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got["partId"] != testPartID || got["status"] != "processing" {
		t.Fatalf("body = %v", got)
	}
}

func TestStartVideoHandler_StartsAsyncAndReturns202(t *testing.T) {
	mem := memory.StoryMemory{
		Characters: []memory.Character{{Name: "Mara", Appearance: "red cloak"}},
		Locations:  []memory.Location{},
		Threads:    []string{},
	}
	store := &fakeStore{
		claimVideoJobFn: func(_ context.Context, userID, partID string) (db.VideoPartInput, bool, bool, error) {
			return db.VideoPartInput{
				PartID:     partID,
				AIText:     "Lantern light flickered across the pier.",
				Memory:     mem,
				Characters: []string{"Mara"},
			}, true, false, nil
		},
	}
	vid := &fakeVideo{}
	h := newTestHandler(store, &fakeAuth{userID: testUserID}, &fakeAI{}, vid)

	rr := doRequest(h, http.MethodPost, "/api/parts/"+testPartID+"/video", testToken, nil)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body=%s", rr.Code, rr.Body.String())
	}
	if len(vid.started) != 1 {
		t.Fatalf("StartAsync called %d times, want 1", len(vid.started))
	}
	if vid.started[0].PartID != testPartID || vid.started[0].AIText != "Lantern light flickered across the pier." {
		t.Fatalf("unexpected JobInput: %+v", vid.started[0])
	}
	if len(vid.started[0].Characters) != 1 || vid.started[0].Characters[0] != "Mara" {
		t.Fatalf("unexpected characters: %v", vid.started[0].Characters)
	}
}

func TestGetPublicStory_OmitsPrivateFields(t *testing.T) {
	videoURL := "https://cdn.example.com/clip.mp4"
	store := &fakeStore{
		getPublicStoryFn: func(_ context.Context, storyID string) (db.PublicStoryRecord, []db.PublicPartRecord, error) {
			if storyID != testStoryID {
				return db.PublicStoryRecord{}, nil, db.ErrNotFound
			}
			return db.PublicStoryRecord{
					ID:         testStoryID,
					Title:      "Public Tale",
					IsPublic:   true,
					Characters: []string{"Mara"},
				}, []db.PublicPartRecord{
					{
						ID:          testPartID,
						PartIndex:   1,
						UserInput:   "Begin",
						AIText:      "Once upon a time.",
						CreatedAt:   time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC),
						VideoURL:    &videoURL,
						VideoStatus: "ready",
					},
				}, nil
		},
	}

	h := newTestHandler(store, &fakeAuth{userID: testUserID}, &fakeAI{}, &fakeVideo{})
	rr := doRequest(h, http.MethodGet, "/api/public/stories/"+testStoryID, "", nil)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}

	var got struct {
		Story map[string]any   `json:"story"`
		Parts []map[string]any `json:"parts"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Parts) != 1 {
		t.Fatalf("len(parts) = %d, want 1", len(got.Parts))
	}

	forbidden := []string{"summary", "memory", "embedding", "recalled_parts", "video_error"}
	for _, key := range forbidden {
		if _, exists := got.Story[key]; exists {
			t.Errorf("story unexpectedly contains private key %q", key)
		}
		if _, exists := got.Parts[0][key]; exists {
			t.Errorf("parts[0] unexpectedly contains private key %q", key)
		}
		if strings.Contains(rr.Body.String(), `"`+key+`"`) {
			t.Errorf("raw body unexpectedly contains key %q: %s", key, rr.Body.String())
		}
	}
}

func TestGenerateHandler_ChatErrorMapsStatusAndSkipsSave(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
	}{
		{"rate limited", ai.ErrRateLimited, http.StatusTooManyRequests},
		{"credits exhausted", ai.ErrCreditsExhausted, http.StatusPaymentRequired},
		{"upstream error", errors.New("boom"), http.StatusBadGateway},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			createCalled := false
			store := &fakeStore{
				createStoryAndPartFn: func(_ context.Context, _ string, _ *string, _, _, _ string, _ []int) (string, db.PartRecord, error) {
					createCalled = true
					return "", db.PartRecord{}, nil
				},
			}
			aiClient := &fakeAI{
				chatFn: func(_ context.Context, _, _ string) (string, error) {
					return "", tc.err
				},
			}
			h := newTestHandler(store, &fakeAuth{userID: testUserID}, aiClient, &fakeVideo{})
			rr := doRequest(h, http.MethodPost, "/api/stories/generate", testToken, map[string]any{
				"storyId":   nil,
				"userInput": "Start a story",
			})
			if rr.Code != tc.status {
				t.Fatalf("status = %d, want %d; body=%s", rr.Code, tc.status, rr.Body.String())
			}
			if createCalled {
				t.Fatalf("CreateStoryAndPart must not be called when story chat fails")
			}
		})
	}
}

func TestGenerateHandler_RAGRecallBackfillAndAgedSummary(t *testing.T) {
	sid := testStoryID
	recent := []ai.PartContext{
		{PartIndex: 2, UserInput: "u2", AIText: "a2"},
		{PartIndex: 3, UserInput: "u3", AIText: "a3"},
		{PartIndex: 4, UserInput: "u4", AIText: "a4"},
		{PartIndex: 5, UserInput: "u5", AIText: "a5"},
		{PartIndex: 6, UserInput: "u6", AIText: "a6"},
	}

	var gotMaxPartIndex, gotMatchLimit int
	var gotMinSim float64
	var gotAgedAfter, gotAgedThrough int
	var savedRecalled []int
	var savedSummary string
	var savedThrough int
	var gotBackfillLimit int

	store := &fakeStore{
		getStoryForGenerateFn: func(_ context.Context, _, _ string) (db.StoryRecord, []ai.PartContext, error) {
			return db.StoryRecord{
				ID:                 sid,
				Title:              "Long Tale",
				Characters:         []string{"Mara"},
				Summary:            "Chapter 1 happened.",
				SummaryThroughPart: 1,
				Memory:             memory.Empty(),
			}, recent, nil
		},
		matchStoryPartsFn: func(_ context.Context, _, _ string, _ []float32, maxPartIndex, limit int, minSim float64) ([]ai.PartContext, error) {
			gotMaxPartIndex = maxPartIndex
			gotMatchLimit = limit
			gotMinSim = minSim
			return []ai.PartContext{{PartIndex: 1, UserInput: "u1", AIText: "The brass key."}}, nil
		},
		createStoryAndPartFn: func(_ context.Context, _ string, _ *string, _, userInput, aiText string, recalledParts []int) (string, db.PartRecord, error) {
			savedRecalled = recalledParts
			return sid, db.PartRecord{
				ID:            testPartID,
				PartIndex:     7,
				UserInput:     userInput,
				AIText:        aiText,
				CreatedAt:     time.Now().UTC(),
				VideoStatus:   "pending",
				RecalledParts: recalledParts,
			}, nil
		},
		listUnindexedPartsFn: func(_ context.Context, _, _, excludePartID string, limit int) ([]db.UnindexedPart, error) {
			if excludePartID != testPartID {
				t.Fatalf("excludePartID = %q, want %q", excludePartID, testPartID)
			}
			gotBackfillLimit = limit
			return []db.UnindexedPart{
				{ID: "p-a", UserInput: "ua", AIText: "aa"},
				{ID: "p-b", UserInput: "ub", AIText: "ab"},
				{ID: "p-c", UserInput: "uc", AIText: "ac"},
			}, nil
		},
		listAgedPartsFn: func(_ context.Context, _, _ string, afterPart, throughPart int) ([]ai.PartContext, error) {
			gotAgedAfter = afterPart
			gotAgedThrough = throughPart
			return []ai.PartContext{{PartIndex: 2, UserInput: "u2", AIText: "a2"}}, nil
		},
		updateStoryMemoryFn: func(_ context.Context, _, _, summary string, through int, _ memory.StoryMemory, _ []string) error {
			savedSummary = summary
			savedThrough = through
			return nil
		},
		countIndexedPartsFn: func(_ context.Context, _, _ string) (int, error) {
			return 5, nil
		},
	}

	embedCalls := 0
	chatCalls := 0
	aiClient := &fakeAI{
		embedFn: func(_ context.Context, _ string) ([]float32, error) {
			embedCalls++
			// 1: query, 2: new part, 3: p-a (ok), 4: p-b (fail -> stop before p-c)
			if embedCalls == 4 {
				return nil, errors.New("transient quota")
			}
			return make([]float32, db.VectorDimension), nil
		},
		chatFn: func(_ context.Context, _, user string) (string, error) {
			chatCalls++
			if chatCalls == 1 {
				if !strings.Contains(user, "Recalled Part 1") {
					t.Errorf("story prompt missing recalled part 1: %s", user)
				}
				return "She turned the brass key in the gate.", nil
			}
			// Legacy empty-memory init should include recent parts + legacy name.
			if !strings.Contains(user, "Legacy Recent Chapters") || !strings.Contains(user, "Mara") {
				t.Errorf("memory prompt missing legacy init context: %s", user)
			}
			return `{"summary":"Chapters 1 and 2 happened.","memory":{"characters":[{"name":"Mara","role":"scout","appearance":"","status":"hopeful"}],"locations":[],"threads":[]}}`, nil
		},
	}

	h := newTestHandler(store, &fakeAuth{userID: testUserID}, aiClient, &fakeVideo{})
	rr := doRequest(h, http.MethodPost, "/api/stories/generate", testToken, map[string]any{
		"storyId":   sid,
		"userInput": "Use the brass key",
	})

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	if gotMaxPartIndex != 1 || gotMatchLimit != 3 || gotMinSim != 0.35 {
		t.Fatalf("MatchStoryParts args = (%d, %d, %v), want (1, 3, 0.35)", gotMaxPartIndex, gotMatchLimit, gotMinSim)
	}
	if len(savedRecalled) != 1 || savedRecalled[0] != 1 {
		t.Fatalf("savedRecalled = %v, want [1]", savedRecalled)
	}
	if gotBackfillLimit != 3 {
		t.Fatalf("backfill limit = %d, want 3", gotBackfillLimit)
	}
	if store.saveEmbeds != 2 {
		t.Fatalf("saveEmbeds = %d, want 2 (new part + p-a; stopped on p-b error)", store.saveEmbeds)
	}
	if gotAgedAfter != 1 || gotAgedThrough != 2 {
		t.Fatalf("ListAgedParts args = (%d, %d), want (1, 2)", gotAgedAfter, gotAgedThrough)
	}
	if savedSummary != "Chapters 1 and 2 happened." || savedThrough != 2 {
		t.Fatalf("summary/through = %q/%d, want updated", savedSummary, savedThrough)
	}
}

func TestStartVideoHandler_AlreadyReadyReturns200(t *testing.T) {
	url := "https://cdn.example.com/ready.mp4"
	store := &fakeStore{
		claimVideoJobFn: func(_ context.Context, _, partID string) (db.VideoPartInput, bool, bool, error) {
			return db.VideoPartInput{PartID: partID, VideoURL: &url}, false, true, nil
		},
		getVideoStatusFn: func(_ context.Context, _, _ string) (db.VideoStatusRecord, error) {
			t.Fatalf("GetVideoStatus must not be called when ClaimVideoJob returns alreadyReady=true")
			return db.VideoStatusRecord{}, nil
		},
	}
	vid := &fakeVideo{}
	h := newTestHandler(store, &fakeAuth{userID: testUserID}, &fakeAI{}, vid)

	rr := doRequest(h, http.MethodPost, "/api/parts/"+testPartID+"/video", testToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	if len(vid.started) != 0 {
		t.Fatalf("StartAsync called %d times, want 0", len(vid.started))
	}
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got["videoUrl"] != url || got["status"] != "ready" {
		t.Fatalf("body = %v", got)
	}
}

func TestCORS_PreflightAndAllowedOrigin(t *testing.T) {
	h := newTestHandler(&fakeStore{}, &fakeAuth{userID: testUserID}, &fakeAI{}, &fakeVideo{})

	req := httptest.NewRequest(http.MethodOptions, "/api/stories", nil)
	req.Header.Set("Origin", "http://localhost:8080")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", rr.Code)
	}
	if got := rr.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:8080" {
		t.Fatalf("Allow-Origin = %q, want http://localhost:8080", got)
	}
	if got := rr.Header().Get("Vary"); got != "Origin" {
		t.Fatalf("preflight Vary = %q, want Origin", got)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req2.Header.Set("Origin", "https://evil.example.com")
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if got := rr2.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unexpected Allow-Origin for disallowed origin: %q", got)
	}
	if got := rr2.Header().Get("Vary"); got != "Origin" {
		t.Fatalf("disallowed origin Vary = %q, want Origin", got)
	}
}

func TestGenerateHandler_BoundsPostSaveContexts(t *testing.T) {
	store := &fakeStore{
		listUnindexedPartsFn: func(_ context.Context, _, _, _ string, _ int) ([]db.UnindexedPart, error) {
			return []db.UnindexedPart{
				{ID: "p-1", UserInput: "u1", AIText: "a1"},
			}, nil
		},
	}

	var embedDeadlines []time.Time
	var chatDeadlines []time.Time
	var chatHasDeadline []bool
	chatIdx := 0

	aiClient := &fakeAI{
		embedFn: func(ctx context.Context, _ string) ([]float32, error) {
			dl, ok := ctx.Deadline()
			if !ok {
				t.Errorf("post-save embed call missing context deadline")
			} else {
				embedDeadlines = append(embedDeadlines, dl)
			}
			return make([]float32, db.VectorDimension), nil
		},
		chatFn: func(ctx context.Context, _, _ string) (string, error) {
			chatIdx++
			dl, ok := ctx.Deadline()
			chatHasDeadline = append(chatHasDeadline, ok)
			chatDeadlines = append(chatDeadlines, dl)
			if chatIdx == 1 {
				return "The lantern glowed steadily.", nil
			}
			return `{"summary":"","memory":{"characters":[],"locations":[],"threads":[]}}`, nil
		},
	}

	h := newTestHandler(store, &fakeAuth{userID: testUserID}, aiClient, &fakeVideo{})
	rr := doRequest(h, http.MethodPost, "/api/stories/generate", testToken, map[string]any{
		"storyId":   nil,
		"userInput": "Light the lantern",
	})

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	if len(embedDeadlines) != 2 {
		t.Fatalf("embed calls with deadlines = %d, want 2 (new part + backfill)", len(embedDeadlines))
	}
	for i, dl := range embedDeadlines {
		rem := time.Until(dl)
		if rem <= 0 || rem > 16*time.Second {
			t.Errorf("embed[%d] remaining deadline = %v, want (0, 16s]", i, rem)
		}
	}
	if len(chatHasDeadline) != 2 {
		t.Fatalf("chat calls = %d, want 2", len(chatHasDeadline))
	}
	if !chatHasDeadline[1] {
		t.Fatalf("memory update chat call missing context deadline")
	}
	if rem := time.Until(chatDeadlines[1]); rem <= 0 || rem > 26*time.Second {
		t.Errorf("memory update remaining deadline = %v, want (0, 26s]", rem)
	}
}
