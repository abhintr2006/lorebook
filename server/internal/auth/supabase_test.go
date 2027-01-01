package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toxicbishop/lorebook/server/internal/auth"
)

func TestVerify_ValidTokenAndCacheHit(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/auth/v1/user" {
			t.Errorf("expected path /auth/v1/user, got %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("expected Authorization Bearer tok, got %q", got)
		}
		if got := r.Header.Get("apikey"); got != "pub-key" {
			t.Errorf("expected apikey pub-key, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"user-123","email":"user@example.com"}`))
	}))
	defer srv.Close()

	v := auth.NewVerifier(srv.URL+"/", "pub-key", srv.Client(), time.Minute)

	uid, err := v.Verify(context.Background(), "tok")
	if err != nil {
		t.Fatalf("first Verify returned unexpected error: %v", err)
	}
	if uid != "user-123" {
		t.Fatalf("expected user-123, got %q", uid)
	}

	uid2, err := v.Verify(context.Background(), "tok")
	if err != nil {
		t.Fatalf("second Verify returned unexpected error: %v", err)
	}
	if uid2 != "user-123" {
		t.Fatalf("expected user-123 on cache hit, got %q", uid2)
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 1 upstream hit due to cache, got %d", got)
	}
}

func TestVerify_ExpiredCacheRefetches(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"user-123"}`))
	}))
	defer srv.Close()

	v := auth.NewVerifier(srv.URL, "pub-key", srv.Client(), 20*time.Millisecond)

	if _, err := v.Verify(context.Background(), "tok"); err != nil {
		t.Fatalf("first Verify failed: %v", err)
	}
	time.Sleep(35 * time.Millisecond)
	if _, err := v.Verify(context.Background(), "tok"); err != nil {
		t.Fatalf("second Verify failed: %v", err)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("expected 2 upstream hits after TTL expiry, got %d", got)
	}
}

func TestVerify_InvalidTokenReturnsUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	v := auth.NewVerifier(srv.URL, "pub-key", srv.Client(), time.Minute)

	_, err := v.Verify(context.Background(), "bad-tok")
	if !errors.Is(err, auth.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
}

func TestVerify_UpstreamErrorReturnsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	v := auth.NewVerifier(srv.URL, "pub-key", srv.Client(), time.Minute)

	_, err := v.Verify(context.Background(), "tok")
	if !errors.Is(err, auth.ErrUpstreamUnavailable) {
		t.Fatalf("expected ErrUpstreamUnavailable, got %v", err)
	}
}

func TestVerify_EmptyTokenReturnsUnauthorized(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	v := auth.NewVerifier(srv.URL, "pub-key", srv.Client(), time.Minute)

	_, err := v.Verify(context.Background(), "   ")
	if !errors.Is(err, auth.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for whitespace/empty token, got %v", err)
	}
	if _, err := v.Verify(context.Background(), ""); !errors.Is(err, auth.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for empty token, got %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("expected 0 HTTP calls for empty token, got %d", got)
	}
}
