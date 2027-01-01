# Lorebook Go Backend, Persistent Memory & Semantic Recall Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the standalone Go 1.26 backend (`backend/`) with Supabase Auth + Postgres (`pgvector` RAG), an OpenAI-compatible AI client, async fal.ai chapter video jobs, read-only Story Memory UI, and Render + GitHub Pages deployment setup.

**Architecture:** The existing React 19 / TanStack Router app keeps Supabase Auth and calls a dedicated Go `net/http` REST API (`VITE_API_URL`, default `http://localhost:8081`) with Bearer tokens. Go connects directly to Supabase Postgres via `pgx/v5` (with explicit `user_id` scoping), retrieves up to 3 semantically similar older chapters via `pgvector` cosine distance outside the 5-chapter verbatim window, maintains rolling `summary` + structured `memory` JSONB via one OpenAI-compatible JSON call per chapter, and renders fal.ai chapter videos asynchronously in a background goroutine.

**Tech Stack:** Go `1.26.3`, stdlib `net/http` `ServeMux`, `github.com/jackc/pgx/v5`, `github.com/pgvector/pgvector-go`, `github.com/joho/godotenv`, Supabase Auth & Postgres (`pgvector`), React 19, TanStack Router, TypeScript 6, Tailwind CSS 4, Render (Docker), GitHub Pages.

**Spec:** [2027-01-01-persistent-memory-rag-design.md](../specs/2027-01-01-persistent-memory-rag-design.md)

## Global Constraints

- Frontend dev server stays on port `8080`; Go backend defaults to port `8081` (configurable via `PORT`, binds `":" + cfg.Port`).
- No heavy Go frameworks or ORMs (use stdlib `net/http` + `pgx/v5` + `pgvector-go` + `joho/godotenv` only).
- `DATABASE_URL` connects with full privileges and bypasses RLS: every private query in `backend/internal/db` **must** scope by `stories.user_id = $userId`, and public reads **must** filter `is_public = true` with an explicit column allowlist omitting `summary`, `memory`, `embedding`, `recalled_parts`, and `video_error`.
- `match_story_parts` RPC must be `SECURITY INVOKER`, enforce `s.user_id = auth.uid()`, and revoke execute from `PUBLIC` and `anon`.
- Vector column dimension is strictly `vector(1536)`; HNSW cosine partial index (`WHERE embedding IS NOT NULL`).
- Default AI config targets Gemini's OpenAI-compatible endpoint (`https://generativelanguage.googleapis.com/v1beta/openai`, `gemini-2.5-flash`, `gemini-embedding-001`, `1536` dims).
- Keep `stories.characters` synced as deduplicated `string[]` (union with prior names, capped at `25`) for sidebar and public-share compatibility.
- Caps: `memory.characters` max `25` (non-destructive merge), `memory.locations` max `15` (authoritative refresh), `memory.threads` max `12` (authoritative refresh).
- RAG defaults: raw window `5`, top `3` older chapters (`part_index <= oldestRecentPartIndex - 1`), min cosine similarity `0.35`, embedding backfill cap `3` chapters per turn.
- Keep `backend/.env` and `backend/bin/` gitignored; do not modify the existing root `.env`.
- Retire `.github/workflows/deploy-cloudflare.yaml` (no Cloudflare deployment).

## Review Focus

- **Supabase transaction pooler URL (`:6543`)** breaking `pgx/v5` prepared statements → handled by `ShouldUseSimpleProtocol` test in Task 5.
- **Legacy story with 12 chapters and empty `memory`** dropping characters from Chapters 9–12 or losing prior `stories.characters` → handled by merge & legacy-init tests in Tasks 3 and 4.
- **Unsupported/failing embedding endpoint or wrong vector dimension** aborting chapter generation → handled by dimension-mismatch test in Task 4 and non-fatal embedding handler test in Task 7.
- **LLM returning markdown-fenced JSON, invalid JSON, or blank character fields** corrupting stored memory → handled by fence-strip & blank-field tests in Task 3 and invalid-JSON handler test in Task 7.
- **Double-clicking video Retry or anonymous access to private/public fields** triggering duplicate paid fal.ai renders or leaking private columns → handled by duplicate-processing, auth-required, and public-field-omission tests in Task 7.

## File Structure

| Path | Responsibility |
| --- | --- |
| `supabase/migrations/20270101000000_persistent_memory_rag.sql` | Forward migration: `pgvector`, `stories` memory columns, `story_parts` embedding + `recalled_parts`, HNSW index, owner-only `match_story_parts` RPC |
| `src/integrations/supabase/types.ts` | Updated generated-style TypeScript DB types for new columns & RPC |
| `backend/go.mod`, `backend/go.sum`, `backend/.env.example`, `.gitignore` | Go module, env template, ignore rules for `backend/.env` & `backend/bin/` |
| `backend/internal/config/config.go` | Env parsing, defaults, validation |
| `backend/internal/auth/supabase.go` | Bearer token verification via `/auth/v1/user` with 60s SHA-256-keyed TTL cache |
| `backend/internal/memory/memory.go` | `Character`, `Location`, `StoryMemory`, `MemoryUpdate`, fence stripping, caps, merge & legacy sync |
| `backend/internal/ai/client.go` | OpenAI-compatible `Chat` + `Embed` HTTP client |
| `backend/internal/ai/prompts.go` | 4-layer story prompt, memory-update prompt (with legacy init), video prompt |
| `backend/internal/db/db.go` | `pgxpool` setup, pooler simple-protocol detection, `pgvector` type registration |
| `backend/internal/db/stories.go` | Owner-scoped story/part CRUD, public story allowlist, video job state transitions |
| `backend/internal/db/memory.go` | `MatchStoryParts`, `CountIndexedParts`, `ListUnindexedParts`, `SaveEmbedding`, `ListAgedParts` |
| `backend/internal/video/fal.go` | fal.ai queue submit/poll client + detached-context goroutine job runner |
| `backend/internal/httpapi/server.go` | Go 1.26 `ServeMux`, CORS, auth middleware, JSON helpers, store/AI/video interfaces |
| `backend/internal/httpapi/handlers.go` | All 9 HTTP handlers including full 10-step `POST /api/stories/generate` |
| `backend/cmd/server/main.go` | Entry point wiring config, DB, auth, AI, video runner, graceful shutdown |
| `src/lib/story-memory.ts` | Shared frontend types (`StoryMemory`, `StoryMeta`, `Part`, API payload types) |
| `src/lib/api.ts` | Thin fetch wrapper targeting `VITE_API_URL` with Supabase Bearer token |
| `src/components/memory-sheet.tsx` | Read-only Story Memory `Sheet` UI |
| `src/components/story-workspace.tsx` | Memory toggle button, recall badges, async `202` video polling, API wiring |
| `src/components/app-sidebar.tsx` | Switch `listStories`/`deleteStory` to `src/lib/api.ts` |
| `src/routes/_app/story.$storyId.tsx` | Client-side story load (avoids SSR 401), loading/404 states |
| `src/routes/share.$storyId.tsx` | Unauthenticated `getPublicStory` via `src/lib/api.ts` |
| `src/lib/story.functions.ts` | Delete once all callers migrate to `src/lib/api.ts` |
| `backend/Dockerfile`, `render.yaml` | Multi-stage Go container & Render Blueprint |
| `.github/workflows/pages.yaml` | Pass `VITE_API_URL`, `VITE_SUPABASE_URL`, `VITE_SUPABASE_PUBLISHABLE_KEY` |
| `.github/workflows/ci.yaml` | Add Go `vet`/`test`/`build` job |
| `.github/workflows/deploy-cloudflare.yaml` | Delete |

---

### Task 1: Database Migration & Supabase Types

**Files:**
- Create: `supabase/migrations/20270101000000_persistent_memory_rag.sql`
- Modify: `src/integrations/supabase/types.ts`

**Interfaces:**
- Produces SQL schema:
  - `public.stories`: adds `summary TEXT NOT NULL DEFAULT ''`, `summary_through_part INTEGER NOT NULL DEFAULT 0`, `memory JSONB NOT NULL DEFAULT '{"characters":[],"locations":[],"threads":[]}'::jsonb`
  - `public.story_parts`: adds `embedding vector(1536)`, `recalled_parts INTEGER[] NOT NULL DEFAULT '{}'::integer[]`
  - Index `idx_story_parts_embedding` (`USING hnsw (embedding vector_cosine_ops) WHERE embedding IS NOT NULL`)
  - RPC `public.match_story_parts(p_story_id UUID, p_query_embedding vector(1536), p_max_part_index INTEGER, p_match_count INTEGER DEFAULT 3, p_min_similarity DOUBLE PRECISION DEFAULT 0.35)` (`SECURITY INVOKER`, owner check via `auth.uid()`, `REVOKE` from `PUBLIC, anon`, `GRANT` to `authenticated`)

- [ ] **Step 1: Write the migration file**

Create `supabase/migrations/20270101000000_persistent_memory_rag.sql` with the exact SQL from spec §5.3 (`CREATE EXTENSION IF NOT EXISTS vector`, `ALTER TABLE public.stories`, `ALTER TABLE public.story_parts`, partial HNSW index, `match_story_parts` function, `REVOKE`/`GRANT`).

- [ ] **Step 2: Update `src/integrations/supabase/types.ts`**

Add `summary: string`, `summary_through_part: number`, `memory: Json` to `stories` (`Row`, `Insert`, `Update`); add `embedding: string | null`, `recalled_parts: number[]` to `story_parts` (`Row`, `Insert`, `Update`); add `match_story_parts` under `Functions`.

- [ ] **Step 3: Verify TypeScript compiles**

Run: `pnpm exec tsc --noEmit`
Expected: exit 0 with no errors.

- [ ] **Step 4: Commit**

```bash
git add -- supabase/migrations/20270101000000_persistent_memory_rag.sql src/integrations/supabase/types.ts
git commit -m "Add pgvector RAG and Story Memory migration and types"
```

---

### Task 2: Go Backend Foundation, Config & Supabase Auth Verifier

**Files:**
- Modify: `.gitignore`
- Create: `backend/go.mod`
- Create: `backend/.env.example`
- Create: `backend/internal/config/config.go`
- Create: `backend/internal/auth/supabase.go`
- Test: `backend/internal/auth/supabase_test.go`

**Interfaces:**
- Produces:
  - `config.Config` struct with fields `Port`, `CORSOrigins []string`, `DatabaseURL`, `SupabaseURL`, `SupabasePublishableKey`, `AIBaseURL`, `AIAPIKey`, `AIChatModel`, `AIEmbeddingModel`, `AIEmbeddingDimensions int`, `FalKey`
  - `config.Load() (Config, error)` (calls `godotenv.Load()` ignoring missing file, applies spec §5.2 defaults, trims trailing slashes from URLs, errors on missing `DATABASE_URL`, `SUPABASE_URL`, `SUPABASE_PUBLISHABLE_KEY`, `AI_BASE_URL`, or missing `AI_API_KEY` when `AI_BASE_URL` is non-localhost)
  - `auth.Verifier` with `NewVerifier(supabaseURL, publishableKey string, httpClient *http.Client, ttl time.Duration) *Verifier`
  - `(*auth.Verifier).Verify(ctx context.Context, token string) (string, error)` returning `auth.ErrUnauthorized` on invalid/401/403 token and `auth.ErrUpstreamUnavailable` on network/5xx failure

- [ ] **Step 1: Update `.gitignore`, create `backend/.env.example`, and initialize `backend/go.mod`**

Append `backend/.env` and `backend/bin/` to `.gitignore`. Write `backend/.env.example` with every variable from spec §5.2 plus commented OpenAI/OpenRouter/Ollama examples. Run `go mod init github.com/toxicbishop/lorebook/backend` in `backend/` and fetch `github.com/jackc/pgx/v5`, `github.com/pgvector/pgvector-go`, and `github.com/joho/godotenv`.

- [ ] **Step 2: Write failing auth verifier tests (`backend/internal/auth/supabase_test.go`)**

Tests using `httptest.NewServer`:
- `TestVerify_ValidTokenAndCacheHit`: first call hits `/auth/v1/user` with `Authorization: Bearer tok` and `apikey` header, returns `"user-123"`; second call within TTL hits cache (`hits == 1`).
- `TestVerify_ExpiredCacheRefetches`: with short TTL (e.g. `20ms`), sleeps `35ms` and confirms `hits == 2`.
- `TestVerify_InvalidTokenReturnsUnauthorized`: server returns `401` → `errors.Is(err, auth.ErrUnauthorized)`.
- `TestVerify_UpstreamErrorReturnsUnavailable`: server returns `502` → `errors.Is(err, auth.ErrUpstreamUnavailable)`.
- `TestVerify_EmptyTokenReturnsUnauthorized`: empty string fails without HTTP call.

- [ ] **Step 3: Run tests to verify failure**

Run: `cd backend; go test ./internal/auth/...`
Expected: FAIL (package/symbols undefined).

- [ ] **Step 4: Implement `backend/internal/config/config.go` and `backend/internal/auth/supabase.go`**

In `auth.Verifier`, hash tokens with `sha256.Sum256` before storing in a mutex-protected map (`maxEntries = 1024`, evict expired entries when full).

- [ ] **Step 5: Run tests and verify pass**

Run: `cd backend; go test -v ./internal/auth/...; go vet ./...`
Expected: PASS, vet clean.

- [ ] **Step 6: Commit**

```bash
git add -- .gitignore backend/go.mod backend/go.sum backend/.env.example backend/internal/config backend/internal/auth
git commit -m "Scaffold Go backend module, config loader, and Supabase auth verifier"
```

---

### Task 3: Structured Memory Schema, Fence Stripping & Merge Rules

**Files:**
- Create: `backend/internal/memory/memory.go`
- Test: `backend/internal/memory/memory_test.go`

**Interfaces:**
- Produces:
  - `Character{Name, Role, Appearance, Status string}`
  - `Location{Name, Description string}`
  - `StoryMemory{Characters []Character, Locations []Location, Threads []string}`
  - `MemoryUpdate{Summary string, Memory StoryMemory}`
  - `Empty() StoryMemory`
  - `(StoryMemory) IsEmpty() bool`
  - `StripCodeFences(raw string) string`
  - `ParseMemoryUpdate(raw string) (MemoryUpdate, error)`
  - `MergeMemory(prev StoryMemory, next StoryMemory) StoryMemory`
  - `SyncCharacterNames(existing []string, mem StoryMemory) []string`
  - Constants `MaxCharacters = 25`, `MaxLocations = 15`, `MaxThreads = 12`

- [ ] **Step 1: Write failing tests (`backend/internal/memory/memory_test.go`)**

Tests:
- `TestParseMemoryUpdate_StripsFences`: parses JSON wrapped in ```` ```json ... ``` ```` fences cleanly.
- `TestParseMemoryUpdate_RejectsInvalidJSON`: returns non-nil error on malformed prose.
- `TestMergeMemory_KeepsNonEmptyFieldsOnBlankUpdate`: when `Mara` exists with `Appearance: "crimson coat"`, an update with `Appearance: ""` and `Status: "wounded"` keeps `"crimson coat"` and updates status to `"wounded"`.
- `TestMergeMemory_PreservesExistingAndLegacyNames`: unmentioned character `Bram` is retained; when exceeding `25`, existing characters stay ahead of newly added excess; `SyncCharacterNames` unions prior `["Old Hero"]` with `mem.Characters` case-insensitively and caps at `25`.
- `TestMergeMemory_LocationsAndThreadsRefreshAuthoritatively`: resolved thread removed in `next.Threads` disappears; duplicate locations deduped case-insensitively and capped at `15`; threads capped at `12`.
- `TestIsEmpty`: true only when all three slices are empty.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd backend; go test ./internal/memory/...`
Expected: FAIL.

- [ ] **Step 3: Implement `backend/internal/memory/memory.go`**

Trim whitespace, drop blank names/threads, cap character names at 60 runes, deduplicate case-insensitively, ensure non-nil slices on output so JSON encodes `[]` rather than `null`.

- [ ] **Step 4: Run tests to verify pass**

Run: `cd backend; go test -v ./internal/memory/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -- backend/internal/memory
git commit -m "Add StoryMemory schema, JSON fence parsing, and merge rules"
```

---

### Task 4: OpenAI-Compatible AI Client & 4-Layer Prompt Builders

**Files:**
- Create: `backend/internal/ai/client.go`
- Create: `backend/internal/ai/prompts.go`
- Test: `backend/internal/ai/client_test.go`

**Interfaces:**
- Consumes: `memory.StoryMemory`
- Produces:
  - `PartContext{PartIndex int, UserInput, AIText string}`
  - `Client` with `NewClient(baseURL, apiKey, chatModel, embeddingModel string, embeddingDims int, httpClient *http.Client) *Client`
  - `(*Client).Chat(ctx context.Context, systemPrompt, userPrompt string) (string, error)`
  - `(*Client).Embed(ctx context.Context, input string) ([]float32, error)`
  - Sentinel errors: `ErrRateLimited`, `ErrCreditsExhausted`, `ErrEmptyResponse`, `ErrEmbeddingDisabled`, `ErrEmbeddingDimension`
  - `BuildStoryPrompts(summary string, mem memory.StoryMemory, recalled []PartContext, recent []PartContext, userInput string) (system, user string)`
  - `BuildMemoryUpdatePrompt(prevSummary string, prevMem memory.StoryMemory, aged []PartContext, legacyRecent []PartContext, legacyNames []string, newPart PartContext) (system, user string)`
  - `BuildVideoPrompt(aiText string, mem memory.StoryMemory, fallbackNames []string) (system, user string)`

- [ ] **Step 1: Write failing tests (`backend/internal/ai/client_test.go`)**

Tests using `httptest.NewServer`:
- `TestClientChat_SuccessAndErrors`: verifies `/chat/completions` payload & Bearer header; checks `429` → `ErrRateLimited`, `402` → `ErrCreditsExhausted`, empty content → `ErrEmptyResponse`.
- `TestClientEmbed_TruncatesAndSendsDimensions`: verifies input truncated to `8000` runes, `dimensions: 1536` included when configured, returns `[]float32` of length `1536`.
- `TestClientEmbed_DimensionMismatchReturnsError`: server returns 4-float vector when expecting `1536` → `errors.Is(err, ai.ErrEmbeddingDimension)`.
- `TestClientEmbed_EmptyModelReturnsDisabled`: returns `ErrEmbeddingDisabled` without HTTP call.
- `TestBuildStoryPrompts_FourLayersInOrder`: output contains Rolling Recap, Story Memory, Recalled Part X, Recent Part Y, and New Direction in that order.
- `TestBuildMemoryUpdatePrompt_LegacyInitIncludesRecentParts`: when `prevMem.IsEmpty()` and `legacyRecent` + `legacyNames` are provided, prompt includes Chapters 9–12 prose and prior character names alongside the new chapter.
- `TestBuildVideoPrompt_IncludesAppearance`: includes character appearance note from `mem.Characters` when present.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd backend; go test ./internal/ai/...`
Expected: FAIL.

- [ ] **Step 3: Implement `backend/internal/ai/client.go` and `backend/internal/ai/prompts.go`**

In `Embed`, omit `dimensions` from the JSON body when `embeddingDims <= 0`, and check `len(vec) == 1536` (spec §5.6). In `BuildStoryPrompts`, omit empty layers gracefully. In `BuildMemoryUpdatePrompt`, instruct the model to return raw JSON matching `{"summary": "...", "memory": {"characters": [...], "locations": [...], "threads": [...]}}` with no markdown fences and to keep `summary` unchanged if no aged-out chapters were provided.

- [ ] **Step 4: Run tests to verify pass**

Run: `cd backend; go test -v ./internal/ai/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -- backend/internal/ai
git commit -m "Add OpenAI-compatible AI client and 4-layer prompt builders"
```

---

### Task 5: Postgres & `pgvector` Repository (`backend/internal/db`)

**Files:**
- Create: `backend/internal/db/db.go`
- Create: `backend/internal/db/stories.go`
- Create: `backend/internal/db/memory.go`
- Test: `backend/internal/db/db_test.go`

**Interfaces:**
- Consumes: `memory.StoryMemory`, `ai.PartContext`
- Produces:
  - `ShouldUseSimpleProtocol(databaseURL string) bool`
  - `Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error)` (registers `pgvector` types via `AfterConnect`)
  - Types: `StorySummaryRow`, `StoryRecord`, `PartRecord`, `PublicStoryRecord`, `PublicPartRecord`, `VideoStatusRecord`, `UnindexedPart`, `VideoPartInput`
  - `ErrNotFound`
  - `Store` wrapping `*pgxpool.Pool` with `NewStore(pool *pgxpool.Pool) *Store`
  - Methods (every private method strictly scopes by `user_id`!):
    - `ListStories(ctx, userID) ([]StorySummaryRow, error)`
    - `GetStory(ctx, userID, storyID) (StoryRecord, []PartRecord, int, error)`
    - `GetStoryForGenerate(ctx, userID, storyID) (StoryRecord, []ai.PartContext, error)` (last 5 chronological)
    - `CreateStoryAndPart(ctx, userID, storyID *string, title, userInput, aiText string, recalledParts []int) (string, PartRecord, error)` (transactional when creating new story; computes `nextIndex` from `COALESCE(MAX(part_index), 0) + 1`)
    - `UpdateStoryMemory(ctx, userID, storyID, summary string, summaryThroughPart int, mem memory.StoryMemory, characters []string) error`
    - `TouchStoryUpdatedAt(ctx, userID, storyID string) error`
    - `SetStoryPublic(ctx, userID, storyID string, isPublic bool) error`
    - `DeleteStory(ctx, userID, storyID string) error`
    - `GetPublicStory(ctx, storyID string) (PublicStoryRecord, []PublicPartRecord, error)` (explicit column allowlist omitting private fields)
    - `MatchStoryParts(ctx, userID, storyID string, query []float32, maxPartIndex, limit int, minSimilarity float64) ([]ai.PartContext, error)` (re-sorted ascending by `part_index`)
    - `SaveEmbedding(ctx, userID, partID string, vec []float32) error`
    - `ListUnindexedParts(ctx, userID, storyID, excludePartID string, limit int) ([]UnindexedPart, error)`
    - `ListAgedParts(ctx, userID, storyID string, afterPart, throughPart int) ([]ai.PartContext, error)`
    - `CountIndexedParts(ctx, userID, storyID string) (int, error)`
    - `ClaimVideoJob(ctx, userID, partID string) (part VideoPartInput, started bool, alreadyReady bool, err error)` (atomic check/set `processing` inside transaction/UPDATE guard)
    - `GetVideoStatus(ctx, userID, partID string) (VideoStatusRecord, error)`
    - `CompleteVideoJob(ctx, partID, videoURL string) error`
    - `FailVideoJob(ctx, partID, errMsg string) error`

- [ ] **Step 1: Write failing unit tests (`backend/internal/db/db_test.go`)**

Tests:
- `TestShouldUseSimpleProtocol`: returns `true` for `postgresql://u:p@aws-0-us.pooler.supabase.com:6543/postgres` and `?pgbouncer=true`, `false` for `postgresql://u:p@db.xxx.supabase.co:5432/postgres` and `postgres://localhost:5432/lorebook`.
- `TestNormalizeVectorArgs`: invalid/empty UUID parsing helper rejects non-UUID strings cleanly if exposed.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd backend; go test ./internal/db/...`
Expected: FAIL.

- [ ] **Step 3: Implement `db.go`, `stories.go`, and `memory.go`**

Use `pgvector.NewVector(vec)` for parameters, `COALESCE(characters, '[]'::jsonb)`, `COALESCE(recalled_parts, '{}'::integer[])`, and `errors.Is(err, pgx.ErrNoRows)` → `db.ErrNotFound`. Ensure `GetPublicStory` selects only `id, title, is_public, characters` and `id, part_index, user_input, ai_text, created_at, video_url, video_status`.

- [ ] **Step 4: Run tests and vet**

Run: `cd backend; go test -v ./internal/db/...; go vet ./internal/db/...`
Expected: PASS, vet clean.

- [ ] **Step 5: Commit**

```bash
git add -- backend/internal/db
git commit -m "Add pgx/pgvector Postgres store with strict user scoping"
```

---

### Task 6: Background fal.ai Chapter Video Runner (`backend/internal/video`)

**Files:**
- Create: `backend/internal/video/fal.go`
- Test: `backend/internal/video/fal_test.go`

**Interfaces:**
- Consumes: `ai.BuildVideoPrompt`, `memory.StoryMemory`
- Produces:
  - `JobStore` interface: `CompleteVideoJob(ctx context.Context, partID, videoURL string) error`, `FailVideoJob(ctx context.Context, partID, errMsg string) error`
  - `ChatFunc` type: `func(ctx context.Context, system, user string) (string, error)`
  - `JobInput{PartID, AIText string, Memory memory.StoryMemory, Characters []string}`
  - `Runner` with `NewRunner(falKey string, store JobStore, chat ChatFunc, opts ...Option) *Runner` (options for `WithBaseURL`, `WithPollInterval`, `WithTimeout`, `WithHTTPClient` for clean testing)
  - `(*Runner).StartAsync(in JobInput)` (detached `context.Background()` with 6-minute timeout)
  - `(*Runner).Run(ctx context.Context, in JobInput) error` (exported so tests can run synchronously)

- [ ] **Step 1: Write failing tests (`backend/internal/video/fal_test.go`)**

Tests using `httptest.NewServer` and fake `JobStore`:
- `TestRunner_MissingFalKeyMarksFailed`: `falKey == ""` calls `FailVideoJob` with `"FAL_KEY not configured"`.
- `TestRunner_HappyPathCompletesVideo`: fake fal submit returns `status_url`/`response_url`, status returns `IN_PROGRESS` then `COMPLETED`, response returns `{ "video": { "url": "https://cdn.example/v.mp4" } }` → `CompleteVideoJob` receives that URL.
- `TestRunner_ChatFailureFallsBackToTruncatedPrompt`: `chat` returns error, runner still submits to fal.ai with truncated `AIText` and completes.
- `TestRunner_FalFailureMarksFailed`: status returns `FAILED` → `FailVideoJob` called.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd backend; go test ./internal/video/...`
Expected: FAIL.

- [ ] **Step 3: Implement `backend/internal/video/fal.go`**

Default submit URL `https://queue.fal.run/fal-ai/wan/v2.2-5b/text-to-video`, `num_frames: 81`, `resolution: "720p"`, `aspect_ratio: "16:9"`, `enable_safety_checker: true`, poll interval `4s`, poll deadline `5m`.

- [ ] **Step 4: Run tests to verify pass**

Run: `cd backend; go test -v ./internal/video/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -- backend/internal/video
git commit -m "Add async fal.ai chapter video runner"
```

---

### Task 7: HTTP API Server, Handlers & `cmd/server/main.go`

**Files:**
- Create: `backend/internal/httpapi/server.go`
- Create: `backend/internal/httpapi/handlers.go`
- Create: `backend/cmd/server/main.go`
- Test: `backend/internal/httpapi/handlers_test.go`

**Interfaces:**
- Consumes: `config.Config`, `auth.Verifier` (via `TokenVerifier` interface), `db.Store` (via `Store` interface), `ai.Client` (via `AIClient` interface), `video.Runner` (via `VideoStarter` interface), `memory.*`
- Produces:
  - `httpapi.NewHandler(deps Deps) http.Handler` registering all 9 routes from spec §5.5:
    - `GET /healthz`
    - `GET /api/stories`
    - `POST /api/stories/generate`
    - `GET /api/stories/{storyId}`
    - `PATCH /api/stories/{storyId}/visibility`
    - `DELETE /api/stories/{storyId}`
    - `POST /api/parts/{partId}/video`
    - `GET /api/parts/{partId}/video`
    - `GET /api/public/stories/{storyId}`
  - JSON error contract: `{ "error": "<message>" }`

- [ ] **Step 1: Write failing handler tests (`backend/internal/httpapi/handlers_test.go`)**

Tests with fake `Store`, `TokenVerifier`, `AIClient`, `VideoStarter`:
- `TestHealthz`: returns `200 {"ok":true}` without auth.
- `TestPrivateRoutes_RequireAuth`: missing/invalid Bearer header returns `401` on `GET /api/stories`, `POST /api/stories/generate`, `GET /api/stories/{id}`, `PATCH /api/stories/{id}/visibility`, `DELETE /api/stories/{id}`, `POST /api/parts/{id}/video`, `GET /api/parts/{id}/video`.
- `TestGenerateHandler_NewStoryCreatesAndUpdatesMemory`: creates story, embeds new part, runs memory update, returns `storyId`, `part`, `characters`, `summary`, `summaryThroughPart`, `memory`, `indexedCount`.
- `TestGenerateHandler_EmbeddingFailureStillSavesChapter`: `Embed` returns error → response is still `200` with saved chapter and empty `recalled_parts`.
- `TestGenerateHandler_InvalidMemoryJSONPreservesPriorMemory`: memory `Chat` returns garbage → response is `200`, `TouchStoryUpdatedAt` called, prior `summary`/`memory`/`characters` preserved.
- `TestStartVideoHandler_AlreadyProcessingSkipsDuplicate`: `ClaimVideoJob` returns `started=false, alreadyReady=false` → returns `202` without calling `VideoStarter.StartAsync`.
- `TestStartVideoHandler_StartsAsyncAndReturns202`: `ClaimVideoJob` returns `started=true` → calls `StartAsync` once and returns `202`.
- `TestGetPublicStory_OmitsPrivateFields`: response JSON keys on `story` and `parts[0]` do not contain `summary`, `memory`, `embedding`, `recalled_parts`, or `video_error`.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd backend; go test ./internal/httpapi/...`
Expected: FAIL.

- [ ] **Step 3: Implement `server.go`, `handlers.go`, and `cmd/server/main.go`**

Wire the exact 10-step `POST /api/stories/generate` flow from spec §5.8 (including backfill cap `3`, stopping backfill on first error, legacy init check when `prevMem.IsEmpty() && len(recent) > 0`, and keeping `summary`/`summaryThroughPart` unchanged when `aged` is empty). Add CORS middleware matching `CORS_ORIGINS` (plus `OPTIONS` preflight `204`). In `main.go`, handle `SIGINT`/`SIGTERM` graceful shutdown with `10s` timeout.

- [ ] **Step 4: Run full Go test, vet, and build checks**

Run: `cd backend; go test -v ./...; go vet ./...; go build ./cmd/server`
Expected: All tests PASS, vet clean, binary builds. (Remove the built `server.exe` binary if written to `backend/`.)

- [ ] **Step 5: Commit**

```bash
git add -- backend/internal/httpapi backend/cmd/server
git commit -m "Implement Go HTTP API server, RAG generate flow, and main entry point"
```

---

### Task 8: Frontend Shared Types & API Client

**Files:**
- Create: `src/lib/story-memory.ts`
- Create: `src/lib/api.ts`

**Interfaces:**
- Produces:
  - `src/lib/story-memory.ts`: `CharacterEntry`, `LocationEntry`, `StoryMemory`, `Part`, `StoryMeta`, `StoryListItem`, `VideoStatusResponse`, `GeneratePartResponse`, `GetStoryResponse`, `PublicStoryResponse`, `emptyStoryMemory()`
  - `src/lib/api.ts`:
    - `listStories(): Promise<{ stories: StoryListItem[] }>`
    - `getStory(storyId: string): Promise<GetStoryResponse>`
    - `generateStoryPart(input: { storyId: string | null; userInput: string }): Promise<GeneratePartResponse>`
    - `setStoryPublic(storyId: string, isPublic: boolean): Promise<{ ok: true; isPublic: boolean }>`
    - `deleteStory(storyId: string): Promise<{ ok: true }>`
    - `getPublicStory(storyId: string): Promise<PublicStoryResponse>` (no auth header; returns `{ story: null, parts: [] }` on `404`)
    - `startChapterVideo(partId: string): Promise<{ partId?: string; videoUrl?: string; status: "processing" | "ready" }>`
    - `getChapterVideoStatus(partId: string): Promise<VideoStatusResponse>`

- [ ] **Step 1: Create `src/lib/story-memory.ts`**

Match Go JSON field names exactly (`id`, `title`, `is_public`, `characters`, `summary`, `summaryThroughPart`, `memory`, `indexedCount`, `recalled_parts`, `video_url`, `video_status`, `video_error`, `videoUrl`, `videoStatus`, `videoError`).

- [ ] **Step 2: Create `src/lib/api.ts`**

Read `import.meta.env.VITE_API_URL || "http://localhost:8081"`, strip trailing slash. Authenticated requests call `supabase.auth.getSession()` and attach `Authorization: Bearer <access_token>`. Parse `{ error }` JSON responses into thrown `Error` instances; handle `404` cleanly in `getPublicStory`.

- [ ] **Step 3: Typecheck & lint**

Run: `pnpm exec tsc --noEmit; pnpm exec eslint src/lib/story-memory.ts src/lib/api.ts`
Expected: zero errors.

- [ ] **Step 4: Commit**

```bash
git add -- src/lib/story-memory.ts src/lib/api.ts
git commit -m "Add frontend StoryMemory types and Go API client wrapper"
```

---

### Task 9: Read-Only `MemorySheet`, Workspace Polling & Route Migration

**Files:**
- Create: `src/components/memory-sheet.tsx`
- Modify: `src/components/story-workspace.tsx`
- Modify: `src/components/app-sidebar.tsx`
- Modify: `src/routes/_app/story.$storyId.tsx`
- Modify: `src/routes/share.$storyId.tsx`
- Delete: `src/lib/story.functions.ts`

**Interfaces:**
- Consumes: `src/lib/api.ts`, `src/lib/story-memory.ts`, `src/components/ui/sheet.tsx`
- Produces:
  - `MemorySheet({ open, onOpenChange, summary, summaryThroughPart, memory, indexedCount, totalParts })`
  - Updated `StoryWorkspace` props accepting `initialStory: StoryMeta | null`, `initialParts: Part[]`, `initialIndexedCount?: number`, `onAfterGenerate?: (storyId: string) => void`

- [ ] **Step 1: Create `src/components/memory-sheet.tsx`**

Read-only right-hand `Sheet` styled with Lorebook's midnight-library / warm-gold tokens showing:
- **Recap** (with `"Through chapter X"` subtitle or empty state before Chapter 6: `"Appears automatically once the story grows past 5 chapters — recent chapters are remembered word-for-word."`)
- **Characters** (name, role, appearance, status — omitting blank subfields)
- **Places & Rules** (name + description)
- **Open Threads** (bulleted list)
- Footer status: `"X of Y chapters indexed for semantic recall"`

- [ ] **Step 2: Update `src/components/story-workspace.tsx`**

- Replace `useServerFn` calls with `src/lib/api.ts` (`generateStoryPart`, `setStoryPublic`, `startChapterVideo`, `getChapterVideoStatus`).
- Add **Memory** button (`Brain` icon) next to **Export** opening `MemorySheet`.
- Update header subtitle to show `X parts remembered · Y indexed for recall` (showing indexed count when `parts.length > 5 || indexedCount > 0`).
- Character pills use `story.memory.characters` names if present, falling back to `story.characters`.
- On any part card where `recalled_parts?.length`, render muted pill `Recalled Ch. 1, Ch. 3`.
- Async video polling: `startChapterVideo` expects `202` (`processing`) or `200` (`ready`). Add a `useEffect` polling `getChapterVideoStatus` every `4000ms` for all parts with `video_status === "processing"`, updating status/url/error and cleaning up on unmount.

- [ ] **Step 3: Update `src/components/app-sidebar.tsx`, `src/routes/_app/story.$storyId.tsx`, and `src/routes/share.$storyId.tsx`**

- `app-sidebar.tsx`: call `listStories()` and `deleteStory(id)` from `src/lib/api.ts`.
- `story.$storyId.tsx`: fetch `getStory(storyId)` inside a client-side `useEffect` (avoids SSR 401 since Supabase session lives in browser storage), showing a spinner while loading and `"Story not found."` on 404.
- `share.$storyId.tsx`: fetch `getPublicStory(storyId)` from `src/lib/api.ts` cleanly in the browser (no SSR dependency).

- [ ] **Step 4: Delete `src/lib/story.functions.ts` and verify no stale references remain**

Run: `git rm src/lib/story.functions.ts`
Then verify `pnpm exec tsc --noEmit; pnpm run lint; pnpm run build` all pass with zero errors.

- [ ] **Step 5: Commit**

```bash
git add -- src/components/memory-sheet.tsx src/components/story-workspace.tsx src/components/app-sidebar.tsx src/routes/_app/story.\$storyId.tsx src/routes/share.\$storyId.tsx src/lib/story.functions.ts
git commit -m "Wire frontend to Go API, add read-only MemorySheet and video polling"
```

---

### Task 10: Render Deployment, GitHub Pages/CI Updates & Retire Cloudflare

**Files:**
- Create: `backend/Dockerfile`
- Create: `render.yaml`
- Modify: `.github/workflows/pages.yaml`
- Modify: `.github/workflows/ci.yaml`
- Delete: `.github/workflows/deploy-cloudflare.yaml`

**Interfaces:**
- Produces:
  - `backend/Dockerfile`: multi-stage `golang:1.26-alpine` (`CGO_ENABLED=0 GOOS=linux go build -o /server ./cmd/server`) → `alpine:3.21` with `ca-certificates`, non-root user, `EXPOSE 8081`, `ENTRYPOINT ["/server"]`
  - `render.yaml`: Docker web service (`name: lorebook-api`, `rootDir: backend`, `runtime: docker`, `healthCheckPath: /healthz`) with all `sync: false` env vars from spec §5.11
  - `.github/workflows/pages.yaml`: passes `VITE_API_URL`, `VITE_SUPABASE_URL`, `VITE_SUPABASE_PUBLISHABLE_KEY` from `${{ vars.* }}` during `pnpm run build`
  - `.github/workflows/ci.yaml`: adds `backend` job running `go vet ./...`, `go test ./...`, and `go build ./cmd/server` in `backend/` on Go `1.26`

- [ ] **Step 1: Create `backend/Dockerfile` and `render.yaml`**

Follow spec §5.11 exactly.

- [ ] **Step 2: Update `.github/workflows/pages.yaml` and `.github/workflows/ci.yaml`, delete `.github/workflows/deploy-cloudflare.yaml`**

In `pages.yaml`, pass `VITE_API_URL: ${{ vars.VITE_API_URL }}`, `VITE_SUPABASE_URL: ${{ vars.VITE_SUPABASE_URL }}`, `VITE_SUPABASE_PUBLISHABLE_KEY: ${{ vars.VITE_SUPABASE_PUBLISHABLE_KEY }}` in the build step env. In `ci.yaml`, add a `backend` job using `actions/setup-go@v5` with `go-version: "1.26"` and `cache-dependency-path: backend/go.sum`. Remove `.github/workflows/deploy-cloudflare.yaml` with `git rm`.

- [ ] **Step 3: Validate everything end-to-end**

Run:
```powershell
cd backend; go vet ./...; go test ./...; go build -o bin/server ./cmd/server; Remove-Item bin/server -ErrorAction SilentlyContinue; cd ..
pnpm exec tsc --noEmit; pnpm run lint; pnpm run build
```
Also verify no workflow YAML syntax issues and no remaining references to `story.functions` or `deploy-cloudflare`.

- [ ] **Step 4: Commit**

```bash
git add -- backend/Dockerfile render.yaml .github/workflows/pages.yaml .github/workflows/ci.yaml .github/workflows/deploy-cloudflare.yaml
git commit -m "Add Render Dockerfile/Blueprint, CI Go job, and retire Cloudflare deploy"
```

---

## Self-Review Check

- **Spec coverage:** §5.1 layout (Tasks 2–10), §5.2 env config (Task 2), §5.3 migration + owner-locked RPC (Task 1), §5.4 auth + `:6543` pooler + SQL scoping (Tasks 2 & 5), §5.5 all 9 endpoints (Task 7), §5.6 OpenAI-compatible AI client (Task 4), §5.7 memory schema/merge/legacy sync (Task 3), §5.8 10-step generate flow (Task 7), §5.9 async fal.ai runner + polling (Tasks 6 & 9), §5.10 frontend wiring + `MemorySheet` + recall pills + retiring `story.functions.ts` (Tasks 8 & 9), §5.11 Render + Pages + CI + retiring Cloudflare (Task 10).
- **Type consistency:** `StoryMemory`, `Character`, `Location`, `PartContext`, `StoryRecord`, `PartRecord`, `PublicStoryRecord`, `PublicPartRecord`, `VideoStatusRecord`, `indexedCount`, `summaryThroughPart`, `recalled_parts` match across SQL, Go, and TS.
- **Review Focus:** All 5 high-risk failure modes are pinned to concrete unit/handler tests in Tasks 3, 4, 5, and 7.
- **Note for execution:** Live end-to-end verification against Supabase and an AI provider requires applying `supabase/migrations/20270101000000_persistent_memory_rag.sql` to Supabase and filling `backend/.env` with `DATABASE_URL`, `SUPABASE_URL`, `SUPABASE_PUBLISHABLE_KEY`, and `AI_API_KEY` (plus optional `FAL_KEY`).
