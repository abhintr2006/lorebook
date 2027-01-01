package auth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	defaultHTTPTimeout = 10 * time.Second
	defaultCacheTTL    = 60 * time.Second
	maxCacheEntries    = 1024
	maxResponseBytes   = 1 << 20
)

var (
	// ErrUnauthorized indicates a missing, empty, or rejected auth token.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrUpstreamUnavailable indicates Supabase Auth could not be reached or returned an unexpected error.
	ErrUpstreamUnavailable = errors.New("auth upstream unavailable")
)

type cacheEntry struct {
	userID    string
	expiresAt time.Time
}

// Verifier validates Supabase bearer tokens against /auth/v1/user with an in-memory TTL cache.
type Verifier struct {
	supabaseURL    string
	publishableKey string
	httpClient     *http.Client
	ttl            time.Duration

	mu    sync.Mutex
	cache map[[32]byte]cacheEntry
}

// NewVerifier constructs a Verifier for the given Supabase project URL and publishable key.
func NewVerifier(supabaseURL, publishableKey string, httpClient *http.Client, ttl time.Duration) *Verifier {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	if ttl <= 0 {
		ttl = defaultCacheTTL
	}
	return &Verifier{
		supabaseURL:    strings.TrimRight(strings.TrimSpace(supabaseURL), "/"),
		publishableKey: strings.TrimSpace(publishableKey),
		httpClient:     httpClient,
		ttl:            ttl,
		cache:          make(map[[32]byte]cacheEntry),
	}
}

// Verify validates a bearer token and returns the authenticated Supabase user ID.
func (v *Verifier) Verify(ctx context.Context, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", ErrUnauthorized
	}

	key := sha256.Sum256([]byte(token))
	if userID, ok := v.lookupCache(key); ok {
		return userID, nil
	}

	endpoint := v.supabaseURL + "/auth/v1/user"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("%w: build auth request: %v", ErrUpstreamUnavailable, err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("apikey", v.publishableKey)

	resp, err := v.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: request failed: %v", ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: upstream returned status %d", ErrUpstreamUnavailable, resp.StatusCode)
	}

	var user struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&user); err != nil {
		return "", fmt.Errorf("%w: decode auth response: %v", ErrUpstreamUnavailable, err)
	}
	userID := strings.TrimSpace(user.ID)
	if userID == "" {
		return "", ErrUnauthorized
	}

	v.storeCache(key, userID)
	return userID, nil
}

func (v *Verifier) lookupCache(key [32]byte) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()

	entry, ok := v.cache[key]
	if !ok {
		return "", false
	}
	if !time.Now().Before(entry.expiresAt) {
		delete(v.cache, key)
		return "", false
	}
	return entry.userID, true
}

func (v *Verifier) storeCache(key [32]byte, userID string) {
	now := time.Now()

	v.mu.Lock()
	defer v.mu.Unlock()

	if _, exists := v.cache[key]; !exists && len(v.cache) >= maxCacheEntries {
		for k, entry := range v.cache {
			if !now.Before(entry.expiresAt) {
				delete(v.cache, k)
			}
		}
		if len(v.cache) >= maxCacheEntries {
			var oldestKey [32]byte
			var oldestTime time.Time
			first := true
			for k, entry := range v.cache {
				if first || entry.expiresAt.Before(oldestTime) {
					oldestKey = k
					oldestTime = entry.expiresAt
					first = false
				}
			}
			if !first {
				delete(v.cache, oldestKey)
			}
		}
	}

	v.cache[key] = cacheEntry{
		userID:    userID,
		expiresAt: now.Add(v.ttl),
	}
}
