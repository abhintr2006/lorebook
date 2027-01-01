package config

import (
	"reflect"
	"strings"
	"testing"
)

func setRequiredBaseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("PORT", "")
	t.Setenv("CORS_ORIGINS", "")
	t.Setenv("DATABASE_URL", "postgresql://postgres:secret@localhost:5432/postgres")
	t.Setenv("SUPABASE_URL", "https://example.supabase.co/")
	t.Setenv("SUPABASE_PUBLISHABLE_KEY", "sb_publishable_123")
	t.Setenv("AI_BASE_URL", "")
	t.Setenv("AI_API_KEY", "ai-secret")
	t.Setenv("AI_CHAT_MODEL", "")
	t.Setenv("AI_EMBEDDING_DIMENSIONS", "")
	t.Setenv("FAL_KEY", "")
}

func TestLoad_DefaultsAndNormalization(t *testing.T) {
	// Run in temp dir with no .env file so godotenv missing-file handling is exercised.
	t.Chdir(t.TempDir())
	setRequiredBaseEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned unexpected error: %v", err)
	}

	if cfg.Port != "8081" {
		t.Errorf("Port = %q, want 8081", cfg.Port)
	}
	if !reflect.DeepEqual(cfg.CORSOrigins, []string{"http://localhost:8080"}) {
		t.Errorf("CORSOrigins = %v, want [http://localhost:8080]", cfg.CORSOrigins)
	}
	if cfg.SupabaseURL != "https://example.supabase.co" {
		t.Errorf("SupabaseURL = %q, want trailing slash stripped", cfg.SupabaseURL)
	}
	if cfg.AIBaseURL != "https://generativelanguage.googleapis.com/v1beta/openai" {
		t.Errorf("AIBaseURL = %q, want Gemini default", cfg.AIBaseURL)
	}
	if cfg.AIChatModel != "gemini-3.5-flash-lite" {
		t.Errorf("AIChatModel = %q, want gemini-3.5-flash-lite", cfg.AIChatModel)
	}
	if cfg.AIEmbeddingModel != "gemini-embedding-001" {
		t.Errorf("AIEmbeddingModel = %q, want gemini-embedding-001", cfg.AIEmbeddingModel)
	}
	if cfg.AIEmbeddingDimensions != 1536 {
		t.Errorf("AIEmbeddingDimensions = %d, want 1536", cfg.AIEmbeddingDimensions)
	}
}

func TestLoad_CustomCORSAndLocalAIWithoutKey(t *testing.T) {
	t.Chdir(t.TempDir())
	setRequiredBaseEnv(t)
	t.Setenv("CORS_ORIGINS", " http://localhost:8080 , https://example.github.io/ ")
	t.Setenv("AI_BASE_URL", "http://127.0.0.1:11434/v1/")
	t.Setenv("AI_API_KEY", "")
	t.Setenv("AI_EMBEDDING_MODEL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned unexpected error: %v", err)
	}

	wantCORS := []string{"http://localhost:8080", "https://example.github.io/"}
	if !reflect.DeepEqual(cfg.CORSOrigins, wantCORS) {
		t.Errorf("CORSOrigins = %v, want %v", cfg.CORSOrigins, wantCORS)
	}
	if cfg.AIBaseURL != "http://127.0.0.1:11434/v1" {
		t.Errorf("AIBaseURL = %q, want trailing slash stripped", cfg.AIBaseURL)
	}
	if cfg.AIEmbeddingModel != "" {
		t.Errorf("AIEmbeddingModel = %q, want empty when explicitly cleared", cfg.AIEmbeddingModel)
	}
}

func TestLoad_MissingRequiredReturnsError(t *testing.T) {
	t.Chdir(t.TempDir())
	setRequiredBaseEnv(t)
	t.Setenv("AI_API_KEY", "")
	t.Setenv("DATABASE_URL", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error for missing required variables")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") || !strings.Contains(err.Error(), "AI_API_KEY") {
		t.Fatalf("expected error mentioning DATABASE_URL and AI_API_KEY, got %v", err)
	}
}
