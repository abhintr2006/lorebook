package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const (
	defaultPort                  = "8081"
	defaultCORSOrigin            = "http://localhost:8080"
	defaultAIBaseURL             = "https://generativelanguage.googleapis.com/v1beta/openai"
	defaultAIChatModel           = "gemini-3.5-flash-lite"
	defaultAIEmbeddingModel      = "gemini-embedding-001"
	defaultAIEmbeddingDimensions = 1536
)

// Config holds runtime configuration loaded from .env and process environment variables.
type Config struct {
	Port                   string
	CORSOrigins            []string
	DatabaseURL            string
	SupabaseURL            string
	SupabasePublishableKey string
	AIBaseURL              string
	AIAPIKey               string
	AIChatModel            string
	AIEmbeddingModel       string
	AIEmbeddingDimensions  int
	FalKey                 string
}

// Load reads optional .env files and validates required backend environment variables.
func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("load .env: %w", err)
	}

	cfg := Config{
		Port:                   envOrDefault("PORT", defaultPort),
		CORSOrigins:            parseCORSOrigins(os.Getenv("CORS_ORIGINS")),
		DatabaseURL:            strings.TrimSpace(os.Getenv("DATABASE_URL")),
		SupabaseURL:            strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		SupabasePublishableKey: strings.TrimSpace(os.Getenv("SUPABASE_PUBLISHABLE_KEY")),
		AIBaseURL:              strings.TrimRight(envOrDefault("AI_BASE_URL", defaultAIBaseURL), "/"),
		AIAPIKey:               strings.TrimSpace(os.Getenv("AI_API_KEY")),
		AIChatModel:            envOrDefault("AI_CHAT_MODEL", defaultAIChatModel),
		AIEmbeddingModel:       defaultAIEmbeddingModel,
		AIEmbeddingDimensions:  defaultAIEmbeddingDimensions,
		FalKey:                 strings.TrimSpace(os.Getenv("FAL_KEY")),
	}

	// Preserve an explicitly empty AI_EMBEDDING_MODEL="" so embeddings can be intentionally disabled.
	if rawModel, ok := os.LookupEnv("AI_EMBEDDING_MODEL"); ok {
		cfg.AIEmbeddingModel = strings.TrimSpace(rawModel)
	}

	if rawDims := strings.TrimSpace(os.Getenv("AI_EMBEDDING_DIMENSIONS")); rawDims != "" {
		dims, err := strconv.Atoi(rawDims)
		if err != nil || dims < 0 {
			return Config{}, fmt.Errorf("invalid AI_EMBEDDING_DIMENSIONS %q: must be a non-negative integer", rawDims)
		}
		cfg.AIEmbeddingDimensions = dims
	}

	var missing []string
	if cfg.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if cfg.SupabaseURL == "" {
		missing = append(missing, "SUPABASE_URL")
	}
	if cfg.SupabasePublishableKey == "" {
		missing = append(missing, "SUPABASE_PUBLISHABLE_KEY")
	}

	parsedAIURL, err := url.Parse(cfg.AIBaseURL)
	if err != nil || parsedAIURL.Scheme == "" || parsedAIURL.Host == "" {
		return Config{}, fmt.Errorf("invalid AI_BASE_URL %q", cfg.AIBaseURL)
	}
	if cfg.AIAPIKey == "" && !isLocalHost(parsedAIURL.Hostname()) {
		missing = append(missing, "AI_API_KEY")
	}

	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func parseCORSOrigins(raw string) []string {
	var origins []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	if len(origins) == 0 {
		return []string{defaultCORSOrigin}
	}
	return origins
}

func isLocalHost(host string) bool {
	return strings.EqualFold(host, "localhost") || host == "127.0.0.1"
}
