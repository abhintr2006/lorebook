package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/toxicbishop/lorebook/server/internal/ai"
	"github.com/toxicbishop/lorebook/server/internal/auth"
	"github.com/toxicbishop/lorebook/server/internal/db"
	"github.com/toxicbishop/lorebook/server/internal/memory"
	"github.com/toxicbishop/lorebook/server/internal/video"
)

const maxRequestBodyBytes = 1 << 20

// TokenVerifier validates a Supabase bearer token and returns the authenticated user ID.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (string, error)
}

// AIClient provides chat completion and embedding calls.
type AIClient interface {
	Chat(ctx context.Context, systemPrompt, userPrompt string) (string, error)
	Embed(ctx context.Context, input string) ([]float32, error)
}

// VideoStarter launches asynchronous chapter video generation jobs.
type VideoStarter interface {
	StartAsync(in video.JobInput)
}

// Store defines the persistence methods required by the HTTP API handlers.
type Store interface {
	ListStories(ctx context.Context, userID string) ([]db.StorySummaryRow, error)
	GetStory(ctx context.Context, userID, storyID string) (db.StoryRecord, []db.PartRecord, int, error)
	GetStoryForGenerate(ctx context.Context, userID, storyID string) (db.StoryRecord, []ai.PartContext, error)
	CreateStoryAndPart(ctx context.Context, userID string, storyID *string, title, userInput, aiText string, recalledParts []int) (string, db.PartRecord, error)
	UpdateStoryMemory(ctx context.Context, userID, storyID, summary string, summaryThroughPart int, mem memory.StoryMemory, characters []string) error
	TouchStoryUpdatedAt(ctx context.Context, userID, storyID string) error
	SetStoryPublic(ctx context.Context, userID, storyID string, isPublic bool) error
	DeleteStory(ctx context.Context, userID, storyID string) error
	GetPublicStory(ctx context.Context, storyID string) (db.PublicStoryRecord, []db.PublicPartRecord, error)
	ClaimVideoJob(ctx context.Context, userID, partID string) (part db.VideoPartInput, started bool, alreadyReady bool, err error)
	GetVideoStatus(ctx context.Context, userID, partID string) (db.VideoStatusRecord, error)
	MatchStoryParts(ctx context.Context, userID, storyID string, query []float32, maxPartIndex, limit int, minSimilarity float64) ([]ai.PartContext, error)
	SaveEmbedding(ctx context.Context, userID, partID string, vec []float32) error
	ListUnindexedParts(ctx context.Context, userID, storyID, excludePartID string, limit int) ([]db.UnindexedPart, error)
	ListAgedParts(ctx context.Context, userID, storyID string, afterPart, throughPart int) ([]ai.PartContext, error)
	CountIndexedParts(ctx context.Context, userID, storyID string) (int, error)
}

// Deps holds dependencies injected into the HTTP API handler.
type Deps struct {
	Store       Store
	Auth        TokenVerifier
	AI          AIClient
	Video       VideoStarter
	CORSOrigins []string
	Logger      *slog.Logger
}

type server struct {
	deps           Deps
	logger         *slog.Logger
	allowedOrigins map[string]struct{}
	allowAllOrigin bool
}

type userIDContextKey struct{}

// NewHandler builds and returns the HTTP handler with all Lorebook API routes and middleware.
func NewHandler(deps Deps) http.Handler {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	allowed := make(map[string]struct{}, len(deps.CORSOrigins))
	allowAll := false
	for _, raw := range deps.CORSOrigins {
		origin := strings.TrimRight(strings.TrimSpace(raw), "/")
		if origin == "" {
			continue
		}
		if origin == "*" {
			allowAll = true
			continue
		}
		allowed[origin] = struct{}{}
	}

	s := &server{
		deps:           deps,
		logger:         logger,
		allowedOrigins: allowed,
		allowAllOrigin: allowAll,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /api/stories", s.withAuth(s.handleListStories))
	mux.HandleFunc("POST /api/stories/generate", s.withAuth(s.handleGenerateStory))
	mux.HandleFunc("GET /api/stories/{storyId}", s.withAuth(s.handleGetStory))
	mux.HandleFunc("PATCH /api/stories/{storyId}/visibility", s.withAuth(s.handleSetStoryVisibility))
	mux.HandleFunc("DELETE /api/stories/{storyId}", s.withAuth(s.handleDeleteStory))
	mux.HandleFunc("POST /api/parts/{partId}/video", s.withAuth(s.handleStartVideo))
	mux.HandleFunc("GET /api/parts/{partId}/video", s.withAuth(s.handleGetVideoStatus))
	mux.HandleFunc("GET /api/public/stories/{storyId}", s.handleGetPublicStory)

	return s.withCORS(mux)
}

func (s *server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.allowAllOrigin {
			w.Header().Add("Vary", "Origin")
		}
		origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
		if origin != "" {
			if _, ok := s.allowedOrigins[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				if s.allowAllOrigin {
					w.Header().Add("Vary", "Origin")
				}
			} else if s.allowAllOrigin {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			}
		}

		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Max-Age", "86400")
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (s *server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := extractBearerToken(r.Header.Get("Authorization"))
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		userID, err := s.deps.Auth.Verify(r.Context(), token)
		if err != nil {
			if errors.Is(err, auth.ErrUpstreamUnavailable) {
				s.logger.Warn("auth verification unavailable", "error", err)
				writeError(w, http.StatusServiceUnavailable, "authentication service unavailable")
				return
			}
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		ctx := context.WithValue(r.Context(), userIDContextKey{}, userID)
		next(w, r.WithContext(ctx))
	}
}

func userIDFromContext(ctx context.Context) string {
	userID, _ := ctx.Value(userIDContextKey{}).(string)
	return userID
}

func extractBearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", false
	}
	return token, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	// Reject trailing garbage after the first JSON value.
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
