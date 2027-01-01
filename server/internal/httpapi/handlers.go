package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/toxicbishop/lorebook/server/internal/ai"
	"github.com/toxicbishop/lorebook/server/internal/db"
	"github.com/toxicbishop/lorebook/server/internal/memory"
	"github.com/toxicbishop/lorebook/server/internal/video"
)

const (
	rawHistoryWindow    = 5
	ragMatchCount       = 3
	ragMinSimilarity    = 0.35
	embedBackfillCap    = 3
	embedCallTimeout    = 15 * time.Second
	embedTotalBudget    = 25 * time.Second
	memoryUpdateTimeout = 25 * time.Second
	maxTitleRunes       = 60
	maxUserInputRunes   = 2000
)

type generateRequest struct {
	StoryID   *string `json:"storyId"`
	UserInput string  `json:"userInput"`
}

type generateResponse struct {
	StoryID            string             `json:"storyId"`
	Part               db.PartRecord      `json:"part"`
	Characters         []string           `json:"characters"`
	Summary            string             `json:"summary"`
	SummaryThroughPart int                `json:"summaryThroughPart"`
	Memory             memory.StoryMemory `json:"memory"`
	IndexedCount       int                `json:"indexedCount"`
}

type visibilityRequest struct {
	IsPublic *bool `json:"isPublic"`
}

func (s *server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handleListStories(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromContext(r.Context())
	stories, err := s.deps.Store.ListStories(r.Context(), userID)
	if err != nil {
		s.logger.Error("list stories failed", "userId", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to load stories")
		return
	}
	if stories == nil {
		stories = []db.StorySummaryRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"stories": stories})
}

func (s *server) handleGetStory(w http.ResponseWriter, r *http.Request) {
	storyID, err := db.ParseUUID(r.PathValue("storyId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid storyId")
		return
	}

	userID := userIDFromContext(r.Context())
	story, parts, indexedCount, err := s.deps.Store.GetStory(r.Context(), userID, storyID)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "story not found")
		return
	}
	if err != nil {
		s.logger.Error("get story failed", "userId", userID, "storyId", storyID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to load story")
		return
	}

	story.Characters = nonNilStrings(story.Characters)
	story.Memory = ensureNonNilMemory(story.Memory)
	if parts == nil {
		parts = []db.PartRecord{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"story":        story,
		"parts":        parts,
		"indexedCount": indexedCount,
	})
}

func (s *server) handleGenerateStory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := userIDFromContext(ctx)

	// 1. Validate userInput (trimmed, 1..2000 runes) and optional UUID storyId.
	var req generateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	userInput := strings.TrimSpace(req.UserInput)
	inputLen := utf8.RuneCountInString(userInput)
	if inputLen < 1 || inputLen > maxUserInputRunes {
		writeError(w, http.StatusBadRequest, "userInput must be between 1 and 2000 characters")
		return
	}

	var storyID *string
	if req.StoryID != nil {
		trimmedID := strings.TrimSpace(*req.StoryID)
		if trimmedID != "" {
			parsedID, err := db.ParseUUID(trimmedID)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid storyId")
				return
			}
			storyID = &parsedID
		}
	}

	// 2. Load existing story + last 5 parts (if storyId != nil).
	prevCharacters := []string{}
	prevSummary := ""
	prevSummaryThroughPart := 0
	prevMem := memory.Empty()
	recent := []ai.PartContext{}

	if storyID != nil {
		story, recentParts, err := s.deps.Store.GetStoryForGenerate(ctx, userID, *storyID)
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "story not found")
			return
		}
		if err != nil {
			s.logger.Error("load story for generate failed", "userId", userID, "storyId", *storyID, "error", err)
			writeError(w, http.StatusInternalServerError, "failed to load story")
			return
		}
		prevCharacters = nonNilStrings(story.Characters)
		prevSummary = story.Summary
		prevSummaryThroughPart = story.SummaryThroughPart
		prevMem = ensureNonNilMemory(story.Memory)
		recent = recentParts
	}

	oldestRecentPartIndex := 0
	if len(recent) > 0 {
		oldestRecentPartIndex = recent[0].PartIndex
	}

	// 3. Semantic RAG recall (only when oldestRecentPartIndex > 1).
	var recalled []ai.PartContext
	recalledParts := []int{}
	if storyID != nil && oldestRecentPartIndex > 1 {
		queryVec, err := s.deps.AI.Embed(ctx, userInput)
		if err != nil {
			s.logger.Warn("rag query embedding failed", "storyId", *storyID, "error", err)
		} else if len(queryVec) > 0 {
			matched, err := s.deps.Store.MatchStoryParts(
				ctx,
				userID,
				*storyID,
				queryVec,
				oldestRecentPartIndex-1,
				ragMatchCount,
				ragMinSimilarity,
			)
			if err != nil {
				s.logger.Warn("rag match story parts failed", "storyId", *storyID, "error", err)
			} else if len(matched) > 0 {
				recalled = matched
				recalledParts = make([]int, len(matched))
				for i, p := range matched {
					recalledParts[i] = p.PartIndex
				}
			}
		}
	}

	// 4. Build 4-layer prompt.
	sysPrompt, usrPrompt := ai.BuildStoryPrompts(prevSummary, prevMem, recalled, recent, userInput)

	// 5. Generate chapter prose; abort cleanly without inserting story/part on error.
	aiText, err := s.deps.AI.Chat(ctx, sysPrompt, usrPrompt)
	if err != nil {
		switch {
		case errors.Is(err, ai.ErrRateLimited):
			writeError(w, http.StatusTooManyRequests, "ai rate limit exceeded")
		case errors.Is(err, ai.ErrCreditsExhausted):
			writeError(w, http.StatusPaymentRequired, "ai credits exhausted")
		default:
			s.logger.Error("story generation chat failed", "userId", userID, "error", err)
			writeError(w, http.StatusBadGateway, "failed to generate story chapter")
		}
		return
	}
	if strings.TrimSpace(aiText) == "" {
		s.logger.Error("story generation returned empty text", "userId", userID)
		writeError(w, http.StatusBadGateway, "failed to generate story chapter")
		return
	}

	// 6. CreateStoryAndPart in a transaction.
	title := truncateRunes(userInput, maxTitleRunes)
	savedStoryID, part, err := s.deps.Store.CreateStoryAndPart(ctx, userID, storyID, title, userInput, aiText, recalledParts)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "story not found")
		return
	}
	if err != nil {
		s.logger.Error("create story and part failed", "userId", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to save story chapter")
		return
	}
	if part.RecalledParts == nil {
		part.RecalledParts = []int{}
	}

	// 7. Best-effort embed new chapter.
	embedBudgetCtx, cancelEmbedBudget := context.WithTimeout(ctx, embedTotalBudget)
	defer cancelEmbedBudget()
	embedWithTimeout := func(text string) ([]float32, error) {
		callCtx, cancel := context.WithTimeout(embedBudgetCtx, embedCallTimeout)
		defer cancel()
		return s.deps.AI.Embed(callCtx, text)
	}

	embedText := "User direction: " + userInput + "\n\n" + aiText
	embedFailed := false
	newVec, err := embedWithTimeout(embedText)
	if err != nil {
		embedFailed = true
		s.logger.Warn("new chapter embedding failed", "partId", part.ID, "error", err)
	} else if len(newVec) > 0 {
		if err := s.deps.Store.SaveEmbedding(embedBudgetCtx, userID, part.ID, newVec); err != nil {
			s.logger.Warn("save new chapter embedding failed", "partId", part.ID, "error", err)
		}
	}

	// 8. Best-effort backfill up to 3 oldest unindexed chapters, stopping silently on first error.
	if !embedFailed && embedBudgetCtx.Err() == nil {
		unindexed, err := s.deps.Store.ListUnindexedParts(embedBudgetCtx, userID, savedStoryID, part.ID, embedBackfillCap)
		if err != nil {
			s.logger.Warn("list unindexed parts failed", "storyId", savedStoryID, "error", err)
		} else {
			for _, up := range unindexed {
				if embedBudgetCtx.Err() != nil {
					break
				}
				text := "User direction: " + up.UserInput + "\n\n" + up.AIText
				vec, err := embedWithTimeout(text)
				if err != nil || len(vec) == 0 {
					break
				}
				if err := s.deps.Store.SaveEmbedding(embedBudgetCtx, userID, up.ID, vec); err != nil {
					s.logger.Warn("save backfill embedding failed", "partId", up.ID, "error", err)
					break
				}
			}
		}
	}

	// 9. Best-effort memory + rolling summary update.
	newSummary := prevSummary
	newSummaryThroughPart := prevSummaryThroughPart
	newMem := prevMem
	newChars := prevCharacters

	aged := []ai.PartContext{}
	if part.PartIndex > rawHistoryWindow {
		throughPart := part.PartIndex - rawHistoryWindow
		fetched, err := s.deps.Store.ListAgedParts(ctx, userID, savedStoryID, prevSummaryThroughPart, throughPart)
		if err != nil {
			s.logger.Warn("list aged parts failed", "storyId", savedStoryID, "error", err)
		} else {
			aged = fetched
		}
	}

	var legacyRecent []ai.PartContext
	var legacyNames []string
	if prevMem.IsEmpty() && len(recent) > 0 {
		legacyRecent = recent
		legacyNames = prevCharacters
	}

	newPartCtx := ai.PartContext{
		PartIndex: part.PartIndex,
		UserInput: part.UserInput,
		AIText:    part.AIText,
	}
	memSys, memUsr := ai.BuildMemoryUpdatePrompt(prevSummary, prevMem, aged, legacyRecent, legacyNames, newPartCtx)

	memCtx, cancelMem := context.WithTimeout(ctx, memoryUpdateTimeout)
	defer cancelMem()

	memUpdated := false
	rawMem, err := s.deps.AI.Chat(memCtx, memSys, memUsr)
	if err != nil {
		s.logger.Warn("memory update chat failed", "storyId", savedStoryID, "error", err)
	} else if parsed, err := memory.ParseMemoryUpdate(rawMem); err != nil {
		s.logger.Warn("parse memory update failed", "storyId", savedStoryID, "error", err)
	} else {
		mergedMem := memory.MergeMemory(prevMem, parsed.Memory)
		syncedChars := memory.SyncCharacterNames(prevCharacters, mergedMem)
		candidateSummary := prevSummary
		candidateThrough := prevSummaryThroughPart
		if len(aged) > 0 && parsed.Summary != "" {
			candidateSummary = parsed.Summary
			candidateThrough = aged[len(aged)-1].PartIndex
		}
		if err := s.deps.Store.UpdateStoryMemory(ctx, userID, savedStoryID, candidateSummary, candidateThrough, mergedMem, syncedChars); err != nil {
			s.logger.Warn("update story memory failed", "storyId", savedStoryID, "error", err)
		} else {
			newSummary = candidateSummary
			newSummaryThroughPart = candidateThrough
			newMem = mergedMem
			newChars = syncedChars
			memUpdated = true
		}
	}
	if !memUpdated {
		if err := s.deps.Store.TouchStoryUpdatedAt(ctx, userID, savedStoryID); err != nil {
			s.logger.Warn("touch story updated_at failed", "storyId", savedStoryID, "error", err)
		}
	}

	// 10. Compute indexedCount and return full response.
	indexedCount, err := s.deps.Store.CountIndexedParts(ctx, userID, savedStoryID)
	if err != nil {
		s.logger.Warn("count indexed parts failed", "storyId", savedStoryID, "error", err)
		indexedCount = 0
	}

	writeJSON(w, http.StatusOK, generateResponse{
		StoryID:            savedStoryID,
		Part:               part,
		Characters:         nonNilStrings(newChars),
		Summary:            newSummary,
		SummaryThroughPart: newSummaryThroughPart,
		Memory:             ensureNonNilMemory(newMem),
		IndexedCount:       indexedCount,
	})
}

func (s *server) handleSetStoryVisibility(w http.ResponseWriter, r *http.Request) {
	storyID, err := db.ParseUUID(r.PathValue("storyId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid storyId")
		return
	}

	var req visibilityRequest
	if err := decodeJSON(w, r, &req); err != nil || req.IsPublic == nil {
		writeError(w, http.StatusBadRequest, "isPublic boolean is required")
		return
	}

	userID := userIDFromContext(r.Context())
	if err := s.deps.Store.SetStoryPublic(r.Context(), userID, storyID, *req.IsPublic); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "story not found")
			return
		}
		s.logger.Error("set story visibility failed", "userId", userID, "storyId", storyID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to update story visibility")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"isPublic": *req.IsPublic,
	})
}

func (s *server) handleDeleteStory(w http.ResponseWriter, r *http.Request) {
	storyID, err := db.ParseUUID(r.PathValue("storyId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid storyId")
		return
	}

	userID := userIDFromContext(r.Context())
	if err := s.deps.Store.DeleteStory(r.Context(), userID, storyID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "story not found")
			return
		}
		s.logger.Error("delete story failed", "userId", userID, "storyId", storyID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to delete story")
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) handleStartVideo(w http.ResponseWriter, r *http.Request) {
	partID, err := db.ParseUUID(r.PathValue("partId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid partId")
		return
	}

	userID := userIDFromContext(r.Context())
	part, started, alreadyReady, err := s.deps.Store.ClaimVideoJob(r.Context(), userID, partID)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "story part not found")
		return
	}
	if err != nil {
		s.logger.Error("claim video job failed", "userId", userID, "partId", partID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to start video generation")
		return
	}

	if alreadyReady {
		videoURL := ""
		if part.VideoURL != nil {
			videoURL = *part.VideoURL
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"videoUrl": videoURL,
			"status":   "ready",
		})
		return
	}

	if started && s.deps.Video != nil {
		s.deps.Video.StartAsync(video.JobInput{
			PartID:     part.PartID,
			AIText:     part.AIText,
			Memory:     ensureNonNilMemory(part.Memory),
			Characters: nonNilStrings(part.Characters),
		})
	}

	writeJSON(w, http.StatusAccepted, map[string]string{
		"partId": partID,
		"status": "processing",
	})
}

func (s *server) handleGetVideoStatus(w http.ResponseWriter, r *http.Request) {
	partID, err := db.ParseUUID(r.PathValue("partId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid partId")
		return
	}

	userID := userIDFromContext(r.Context())
	status, err := s.deps.Store.GetVideoStatus(r.Context(), userID, partID)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "story part not found")
		return
	}
	if err != nil {
		s.logger.Error("get video status failed", "userId", userID, "partId", partID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to load video status")
		return
	}

	writeJSON(w, http.StatusOK, status)
}

func (s *server) handleGetPublicStory(w http.ResponseWriter, r *http.Request) {
	storyID, err := db.ParseUUID(r.PathValue("storyId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid storyId")
		return
	}

	story, parts, err := s.deps.Store.GetPublicStory(r.Context(), storyID)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "story not found")
		return
	}
	if err != nil {
		s.logger.Error("get public story failed", "storyId", storyID, "error", err)
		writeError(w, http.StatusInternalServerError, "failed to load public story")
		return
	}

	story.Characters = nonNilStrings(story.Characters)
	if parts == nil {
		parts = []db.PublicPartRecord{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"story": story,
		"parts": parts,
	})
}

func ensureNonNilMemory(mem memory.StoryMemory) memory.StoryMemory {
	if mem.Characters == nil {
		mem.Characters = []memory.Character{}
	}
	if mem.Locations == nil {
		mem.Locations = []memory.Location{}
	}
	if mem.Threads == nil {
		mem.Threads = []string{}
	}
	return mem
}

func nonNilStrings(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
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
