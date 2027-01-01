# Lorebook Go Backend, Persistent Memory & Semantic Recall Design

**Date:** 2027-01-01  
**Scope:** Phase 1 of expanding Lorebook (hobby project) — introduce a dedicated Go backend (`backend/`), replace the Lovable-only server functions with an OpenAI-compatible AI client, and upgrade persistent memory to `pgvector` semantic recall (RAG) paired with an automatic, read-only Story Memory panel.

## 1. Intent & Why

Lorebook's core identity is **AI-assisted storytelling with persistent memory and cinematic chapter videos**. Today:
- There is no standalone backend service — server logic lives in TanStack Start server functions (`src/lib/story.functions.ts`), and the required runtime keys (`SUPABASE_SERVICE_ROLE_KEY`, `LOVABLE_API_KEY`, `FAL_KEY`) are not present locally.
- The GitHub Pages deploy builds a static SPA (`nitro: false`), where server functions cannot run.
- "Persistent memory" only sends the last 5 chapters verbatim plus up to 20 flat character name strings (`stories.characters`). Beyond Chapter 5, earlier plot events vanish and characters drift.
- Chapter video rendering polls fal.ai synchronously inside a single HTTP request for up to 5 minutes, risking timeouts.

This phase solves the foundation cleanly while staying simple for a hobby writer:
- A small, idiomatic **Go 1.26 backend** owns API routes, `pgvector` queries, AI/embedding calls, memory updates, and background video rendering.
- **Supabase stays** for Auth and Postgres (`pgvector`), keeping existing login screens and `supabase/migrations/` intact.
- An **OpenAI-compatible AI client** driven by env vars works with Gemini's OpenAI-compatible endpoint, OpenAI, OpenRouter, local Ollama, or Lovable AI Gateway with zero code changes.
- **Automatic, read-only Story Memory** gives writers a rolling recap, structured cast/world memory, and semantic callbacks to older chapters via `pgvector`.

Out of scope for this phase (future phases):
- **Phase 2:** Guided writing controls (edit/regenerate chapters, tone/genre/length, branching paths).
- **Phase 3:** Cinematic chapter video upgrades (on-demand rendering, visual style/appearance consistency, prompt editing).

## 2. Goals, Non-Goals, Anti-Goals

### Goals
- Stand up `backend/` as a standalone Go 1.26 REST API using stdlib `net/http`, `pgx/v5`, `pgvector-go`, and `joho/godotenv`.
- Keep Supabase Auth and `supabase/migrations/` as the source of truth for identity and schema.
- Drive story generation, memory extraction, and embeddings through a single configurable OpenAI-compatible HTTP client.
- Recall relevant older chapters (outside the last-5 raw window) using `pgvector` cosine similarity search.
- Maintain an automatic, read-only rolling recap (`summary`) and structured memory (`characters`, `locations`, `threads`) per story, displayed in a toggleable `Sheet` side panel.
- Move fal.ai video rendering into a background Go goroutine with non-blocking status polling (`202 Accepted` + status endpoint), keeping prompt/UI behavior otherwise unchanged.
- Never block or lose a newly written chapter if embedding generation or memory extraction fails.
- Update the frontend to call the Go API via a thin `src/lib/api.ts` wrapper with the Supabase Bearer token.
- Include deployment setup: `backend/Dockerfile` + `render.yaml` for hosting the Go API on **Render**, wire `VITE_API_URL` into `.github/workflows/pages.yaml`, add Go checks to `.github/workflows/ci.yaml`, and retire `.github/workflows/deploy-cloudflare.yaml`.

### Non-Goals
- Replacing Supabase Auth or migrating off Postgres.
- Manual wiki editing, locking entries, tagging, timelines, or cross-story character sharing.
- New writing controls (editing/regenerating/branching/tone selectors).
- Reworking fal.ai prompts, adding opt-in confirmation, or changing video models.
- Commercial platform features (billing, teams, analytics, moderation).
- Surfacing plot threads, recap, or embeddings on the public `/share/$storyId` page.

### Anti-Goals
- Adding heavy Go frameworks/ORMs (Gin/Fiber/GORM) that fight `pgvector` and Supabase SQL migrations.
- Tight coupling to any single AI vendor or requiring Lovable-only runtime secrets.
- Letting direct Postgres connections bypass authorization checks — every private query must explicitly scope by `user_id = $1`.
- Letting a flaky embedding or memory-extraction call abort chapter creation or drop generated prose.

## 3. Constraints
- **Frontend:** React 19 + TanStack Router + Tailwind CSS 4 (existing shadcn/Radix components including `src/components/ui/sheet.tsx`). Vite dev server defaults to port `8080`.
- **Backend:** Go `1.26.3` installed locally. Defaults to port `8081` (configurable via `PORT`).
- **Database:** Supabase Postgres with `pgvector` enabled (`supabase/migrations/`). Existing project ID in `supabase/config.toml` is `sezicrpcznjbpcbxiyrl`; backend connects via `DATABASE_URL`.
- **AI Gateway:** Any OpenAI-compatible endpoint (`/chat/completions` and `/embeddings`).
- **Secrets hygiene:** Keep `DATABASE_URL`, `AI_API_KEY`, `FAL_KEY`, and `SUPABASE_*` server env vars strictly in `backend/.env` (gitignored). Do not modify the existing root `.env` as part of this feature.

## 4. Approaches

Two sets of architectural choices were decided:

### 4.1 Persistent Memory Strategy
1. **Approach A — Structured JSON on `stories` + single memory-update AI call:** Simplest and cheapest, but relies only on a lossy summary for older chapters.
2. **Approach B — Normalized Postgres tables:** Overkill schema/RLS/dedup complexity for read-only auto-memory.
3. **Approach C — Semantic vector search (`pgvector` RAG) + structured JSON *(Picked)*:** Combines `pgvector` similarity recall over older chapters with readable `summary` + `memory` JSONB on `stories`.

### 4.2 Go Backend & Supabase Integration
1. **Approach 1 — Go stdlib `net/http` + `pgx/v5` (`pgxpool`) + Supabase Auth check *(Picked)*:** Minimal deps, full SQL control for `pgvector`, explicit `user_id` scoping, and effortless goroutine video polling. Needs `DATABASE_URL`.
2. **Approach 2 — Go + Supabase PostgREST HTTP client:** Avoids `DATABASE_URL`, but fights PostgREST filters/RPCs and loses clean transactions and `pgvector` scanning.
3. **Approach 3 — Gin/Fiber + GORM:** Extra framework weight and ORM friction with `pgvector` and Supabase SQL migrations.

### 4.3 Database/Auth & AI Provider
- **Database & Auth:** Keep Supabase for Auth & Postgres (`pgvector`), Go for the API (**Option B** — minimal frontend rewrite).
- **AI Provider:** Configurable OpenAI-compatible HTTP client driven by env vars (**Option 1** — zero lock-in; works with Gemini OpenAI-compatible URL, OpenAI, OpenRouter, Ollama, or Lovable AI Gateway).

## 5. Design

### 5.1 Repository Layout

```text
backend/
  Dockerfile                  # multi-stage Go 1.26 -> minimal Alpine image for Render
  go.mod
  go.sum
  .env.example
  cmd/server/main.go          # config loading, pool init, HTTP server, graceful shutdown
  internal/
    config/config.go          # env parsing + validation
    auth/supabase.go          # Bearer token verification via /auth/v1/user + TTL cache
    db/db.go                  # pgxpool init + pgvector type registration
    db/stories.go             # story & part queries (strict user_id scoping)
    db/memory.go              # pgvector similarity query + backfill helpers
    ai/client.go              # OpenAI-compatible chat + embeddings HTTP client
    ai/prompts.go             # 4-layer story prompt, memory update prompt, video prompt
    memory/memory.go          # StoryMemory structs, JSON fence stripping, validation, merge rules
    video/fal.go              # fal.ai submit/poll client + background job runner
    httpapi/server.go         # Go 1.26 ServeMux routes, CORS, JSON helpers, auth middleware
    httpapi/handlers.go       # route handlers
render.yaml                   # Render Blueprint for one-click Docker service setup
supabase/migrations/
  <timestamp>_persistent_memory_rag.sql
src/lib/
  api.ts                      # frontend fetch wrapper targeting VITE_API_URL
  story-memory.ts             # shared TS types for StoryMemory / API responses
src/components/
  memory-sheet.tsx            # read-only Story Memory Sheet component
```

Root `.gitignore` should include `backend/.env` and build binaries (`backend/bin/`).

### 5.2 Backend Configuration (`backend/.env.example`)

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `PORT` | No | `8081` | HTTP listen port |
| `CORS_ORIGINS` | No | `http://localhost:8080` | Comma-separated allowed browser origins |
| `DATABASE_URL` | **Yes** | — | Supabase Postgres connection string (with `pgvector`) |
| `SUPABASE_URL` | **Yes** | — | Supabase project URL for Auth token checks |
| `SUPABASE_PUBLISHABLE_KEY` | **Yes** | — | Sent as `apikey` header to `/auth/v1/user` |
| `AI_BASE_URL` | **Yes** | `https://generativelanguage.googleapis.com/v1beta/openai` | OpenAI-compatible base URL (no trailing slash) |
| `AI_API_KEY` | **Yes** | — | Provider API key (optional/placeholder only if pointing at local Ollama) |
| `AI_CHAT_MODEL` | No | `gemini-2.5-flash` | Chat completion model ID *(matches default Gemini endpoint; swap for OpenAI/OpenRouter/Ollama)* |
| `AI_EMBEDDING_MODEL` | No | `gemini-embedding-001` | Embedding model ID *(matches default Gemini endpoint; e.g. `text-embedding-3-small` for OpenAI)* |
| `AI_EMBEDDING_DIMENSIONS` | No | `1536` | Requested vector dimension (must match SQL `vector(1536)`) |
| `FAL_KEY` | No | — | Optional; if unset, video jobs transition cleanly to `failed` with `"FAL_KEY not configured"` |

*Note:* If `AI_EMBEDDING_MODEL` is empty or the provider rejects `/embeddings`, the client logs once and returns `nil` without failing story generation.

### 5.3 Database Migration (`supabase/migrations/`)

Single forward migration on top of the existing three migrations:
1. Enable `pgvector`:
   ```sql
   CREATE EXTENSION IF NOT EXISTS vector;
   ```
2. Extend `public.stories` (keeping `characters` JSONB synced as `string[]` for sidebar & share compatibility):
   - `summary TEXT NOT NULL DEFAULT ''`
   - `summary_through_part INTEGER NOT NULL DEFAULT 0`
   - `memory JSONB NOT NULL DEFAULT '{"characters":[],"locations":[],"threads":[]}'::jsonb`
3. Extend `public.story_parts`:
   - `embedding vector(1536)` (nullable — unindexed/failed chapters stay `NULL`)
   - `recalled_parts INTEGER[] NOT NULL DEFAULT '{}'::integer[]`
4. Add partial HNSW cosine index:
   ```sql
   CREATE INDEX IF NOT EXISTS idx_story_parts_embedding
     ON public.story_parts
     USING hnsw (embedding vector_cosine_ops)
     WHERE embedding IS NOT NULL;
   ```
5. Add owner-only `SECURITY INVOKER` RPC `public.match_story_parts(...)` (so direct Supabase PostgREST callers also stay locked down even though Go runs parameterized SQL directly):
   ```sql
   CREATE OR REPLACE FUNCTION public.match_story_parts(
     p_story_id UUID,
     p_query_embedding vector(1536),
     p_max_part_index INTEGER,
     p_match_count INTEGER DEFAULT 3,
     p_min_similarity DOUBLE PRECISION DEFAULT 0.35
   )
   RETURNS TABLE (
     id UUID,
     part_index INTEGER,
     user_input TEXT,
     ai_text TEXT,
     similarity DOUBLE PRECISION
   )
   LANGUAGE sql
   STABLE
   SECURITY INVOKER
   AS $$
     SELECT
       sp.id,
       sp.part_index,
       sp.user_input,
       sp.ai_text,
       1 - (sp.embedding <=> p_query_embedding) AS similarity
     FROM public.story_parts sp
     WHERE sp.story_id = p_story_id
       AND sp.part_index <= p_max_part_index
       AND sp.embedding IS NOT NULL
       AND EXISTS (
         SELECT 1 FROM public.stories s
         WHERE s.id = sp.story_id AND s.user_id = auth.uid()
       )
       AND (1 - (sp.embedding <=> p_query_embedding)) >= p_min_similarity
     ORDER BY sp.embedding <=> p_query_embedding ASC
     LIMIT GREATEST(1, LEAST(p_match_count, 5));
   $$;

   REVOKE EXECUTE ON FUNCTION public.match_story_parts(UUID, vector(1536), INTEGER, INTEGER, DOUBLE PRECISION) FROM PUBLIC, anon;
   GRANT EXECUTE ON FUNCTION public.match_story_parts(UUID, vector(1536), INTEGER, INTEGER, DOUBLE PRECISION) TO authenticated;
   ```
6. Update `src/integrations/supabase/types.ts` to match the new columns and RPC signature.

### 5.4 Auth Verification & Authorization in Go

- Protected routes require `Authorization: Bearer <token>`.
- `internal/auth/supabase.go` validates the token via `GET ${SUPABASE_URL}/auth/v1/user` with headers `Authorization: Bearer <token>` and `apikey: ${SUPABASE_PUBLISHABLE_KEY}`.
  - Extracts `id` (Supabase user UUID) from the JSON response.
  - Works across HS256, RS256, and ES256 Supabase projects with no `SUPABASE_JWT_SECRET`.
  - Caches valid token → userID in an in-memory map keyed by SHA-256 hash of the token (never storing raw tokens) with a `60s` TTL and periodic cleanup (or simple size cap) so rapid requests avoid extra round-trips.
  - On `401`/`403` from Supabase, returns `401 Unauthorized`. On upstream network failure, returns `503 Service Unavailable`.
- **Connection pooling compatibility:** In `internal/db/db.go`, automatically set `pgx.QueryExecModeSimpleProtocol` when `DATABASE_URL` targets Supabase's transaction pooler (port `:6543` or `pooler.supabase.com` without session mode) so `pgx/v5` prepared statements never fail under transaction pooling. Direct/session URLs (`:5432`) continue using normal prepared statements.
- **Direct SQL authorization:** Because `DATABASE_URL` connects with full privileges and bypasses RLS, **every** private query in `internal/db` includes `stories.user_id = $userId` (joining `stories` for `story_parts` operations). Public routes query with an explicit `is_public = true` filter and a strict column allowlist.

### 5.5 HTTP API Contract

All JSON errors return `{ "error": "<message>" }`. Standard CORS allows configured origins, `GET/POST/PATCH/DELETE/OPTIONS`, and `Authorization`/`Content-Type` headers.

| Method & Path | Auth | Request Body | Response |
| --- | --- | --- | --- |
| `GET /healthz` | None | — | `200 { "ok": true }` |
| `GET /api/stories` | Bearer | — | `200 { "stories": [{ id, title, updated_at, is_public, characters }] }` |
| `POST /api/stories/generate` | Bearer | `{ storyId: string \| null, userInput: string (1..2000) }` | `200 { storyId, part, characters, summary, summaryThroughPart, memory, indexedCount }` |
| `GET /api/stories/{storyId}` | Bearer | — | `200 { story: { id, title, is_public, characters, summary, summaryThroughPart, memory }, parts, indexedCount }` |
| `PATCH /api/stories/{storyId}/visibility` | Bearer | `{ isPublic: boolean }` | `200 { ok: true, isPublic }` |
| `DELETE /api/stories/{storyId}` | Bearer | — | `200 { ok: true }` |
| `POST /api/parts/{partId}/video` | Bearer | — | `202 { partId, status: "processing" }` (or `200 { videoUrl, status: "ready" }` if already ready; `202` if already processing) |
| `GET /api/parts/{partId}/video` | Bearer | — | `200 { partId, videoStatus, videoUrl, videoError }` |
| `GET /api/public/stories/{storyId}` | None | — | `200 { story: { id, title, is_public, characters }, parts: [{ id, part_index, user_input, ai_text, created_at, video_url, video_status }] }` or `404` |

*(Public response intentionally omits `summary`, `memory`, `embedding`, `recalled_parts`, and `video_error`.)*

### 5.6 OpenAI-Compatible AI Client (`internal/ai/client.go`)

- `Chat(ctx, systemPrompt, userPrompt) (string, error)`
  - `POST {AI_BASE_URL}/chat/completions` with `{ model: AI_CHAT_MODEL, messages: [...] }`.
  - Surfaces clear errors on `429` (rate limit), `402` (credits exhausted), and empty content.
- `Embed(ctx, input) ([]float32, error)`
  - Truncates input safely to ~8,000 chars.
  - `POST {AI_BASE_URL}/embeddings` with `{ model: AI_EMBEDDING_MODEL, input, dimensions: AI_EMBEDDING_DIMENSIONS }` (omits `dimensions` if `AI_EMBEDDING_DIMENSIONS <= 0`).
  - Verifies returned vector length equals `1536` (the SQL column dimension). If the request fails or dimension mismatches, logs clearly and returns `(nil, err)` — callers degrade gracefully.

### 5.7 Structured Memory Schema & Merge Rules (`internal/memory/memory.go`)

```go
type Character struct {
    Name       string `json:"name"`
    Role       string `json:"role"`
    Appearance string `json:"appearance"`
    Status     string `json:"status"`
}

type Location struct {
    Name        string `json:"name"`
    Description string `json:"description"`
}

type StoryMemory struct {
    Characters []Character `json:"characters"` // capped at 25
    Locations  []Location  `json:"locations"`  // capped at 15
    Threads    []string    `json:"threads"`    // capped at 12
}
```

- **JSON parsing:** Strip optional markdown code fences (` ```json ... ``` `), unmarshal strictly, trim strings, drop blanks.
- **Character merge (non-destructive):** Match by case-insensitive `name`. Existing characters present in the new LLM output update their `role`/`appearance`/`status` (keeping prior non-empty field values if the LLM emits blank strings). Existing characters *not* mentioned in the latest chapter are retained; when trimming to 25, preserve previously known entries before dropping newly added excess.
- **Locations & threads refresh (authoritative):** Replaced by the deduplicated LLM snapshot (capped at 15 / 12) so resolved threads clear out and transient locations do not pile up.
- **`stories.characters` sync:** Deduplicated union of `memory.Characters` names and prior `stories.characters`, capped at 25, so legacy stories never lose known names.

### 5.8 `POST /api/stories/generate` Hybrid 4-Layer Flow

1. **Validate** `userInput` (trimmed, 1..2000 runes) and optional UUID `storyId`.
2. **Load existing state** (if `storyId != nil`):
   - Fetch story (`id, characters, summary, summary_through_part, memory`) scoped by `user_id`. Return `404` if missing.
   - Fetch last `5` `story_parts` ordered by `part_index DESC`, reversed to chronological order.
   - `oldestRecentPartIndex` = earliest `part_index` among those 5 (or `0` if none).
3. **Semantic RAG recall** (only when `oldestRecentPartIndex > 1`):
   - Embed `userInput`.
   - If non-nil, run parameterized cosine query against `story_parts`: `story_id = $1 AND part_index <= oldestRecentPartIndex - 1 AND embedding IS NOT NULL AND (1 - (embedding <=> $2)) >= 0.35 ORDER BY embedding <=> $2 ASC LIMIT 3`.
   - Re-sort matched rows chronologically by `part_index ASC`.
   - `recalledParts` = their `part_index` values.
   - Any embedding/query error logs and falls back to `recalled = []`.
4. **Build 4-layer prompt:**
   - Layer 1 — Rolling Recap (`summary`, if non-empty)
   - Layer 2 — Story Memory (`characters`, `locations`, `threads`)
   - Layer 3 — Recalled Earlier Chapters (`--- Recalled Part X ---`)
   - Layer 4 — Recent Chapters (last 5 verbatim, oldest first)
   - Plus `USER'S NEW DIRECTION`.
5. **Generate chapter prose** via `ai.Chat(...)`. If it fails or returns empty, abort cleanly without inserting an orphaned story or chapter.
6. **Persist story (if new) & new chapter in a transaction:**
   - If `storyId == nil`, insert into `stories` (`title = first 60 runes of userInput`, `user_id = userId`).
   - Compute `nextIndex = lastPartIndex + 1` (or `1`).
   - Insert into `story_parts` (`story_id, part_index, user_input, ai_text, recalled_parts, video_status = 'pending'`).
7. **Embed the new chapter** (`User direction: ...\n\n<aiText>`) and update `story_parts.embedding` (best-effort; non-fatal).
8. **Opportunistic embedding backfill** (best-effort):
   - Query up to `3` oldest chapters in this story where `embedding IS NULL` (excluding the chapter just handled).
   - Embed and store each; stop silently on first provider error so we don't stall on a down endpoint.
9. **Update rolling summary + structured memory** (best-effort):
   - **Always** pass the newly generated chapter (`nextIndex`, `user_input`, `ai_text`) into this call so `memory` (`characters`, `locations`, `threads`) and `stories.characters` stay live starting from Chapter 1.
   - Also fetch any newly aged-out chapters (`part_index > summary_through_part AND part_index <= nextIndex - 5`, ordered ASC) to fold into the rolling recap.
   - **Legacy / empty-memory init:** If `previousMemory` is empty across all three lists and `previousParts` is non-empty, also include `previousParts` in the prompt and seed with `existingCharacters` (`stories.characters`).
   - Single `ai.Chat(...)` call returning strict JSON `{ "summary": "...", "memory": { ... } }`.
   - Parse & apply merge rules (§5.7). If there were no newly aged-out chapters, keep previous `summary` and `summary_through_part` unchanged.
   - Update `stories` (`updated_at, summary, summary_through_part, memory, characters`). On failure/invalid JSON, only bump `updated_at`.
10. **Compute `indexedCount`** (`COUNT(*) FROM story_parts WHERE story_id = $1 AND embedding IS NOT NULL`) and return the full response.

### 5.9 Background Chapter Video Rendering (`internal/video/fal.go`)

- `POST /api/parts/{partId}/video`:
  - Verifies ownership via join on `stories.user_id = $userId`.
  - If `video_status == 'ready'` and `video_url != ''`, returns `200 { videoUrl, status: "ready" }`.
  - Atomically marks `video_status = 'processing', video_error = NULL` only when not already processing (prevents duplicate paid fal.ai submissions on double-click/refresh). If already processing, returns `202 { partId, status: "processing" }`.
  - Spawns a goroutine with a detached context (`context.Background()` + `6 minute` timeout) that:
    1. Summarizes the chapter into a <=60-word cinematic prompt via `ai.Chat` (including character names + any `appearance` note already available in `memory.Characters` as a small bonus, falling back to truncated prose if AI fails).
    2. Submits to `https://queue.fal.run/fal-ai/wan/v2.2-5b/text-to-video` and polls every `4s` up to `5 minutes`.
    3. Writes `video_url`, `video_status = 'ready'` on success, or `video_status = 'failed', video_error = msg` on error/timeout.
  - Returns `202 { partId, status: "processing" }` immediately.
- On server startup, any row left stuck in `video_status = 'processing'` from a previous crash can optionally be left as-is or noted for the builder (simplest: let a `Retry` button or manual reset handle it; out of scope to build a durable job queue for a hobby project).
- On the frontend (`StoryWorkspace`), poll `GET /api/parts/{partId}/video` every `4s` while any part has `video_status === 'processing'`, stopping on `ready`/`failed` or unmount.

### 5.10 Frontend Updates

- **`src/lib/api.ts`:**
  - Reads `VITE_API_URL` (default `http://localhost:8081`).
  - Helper fetches current Supabase access token via `supabase.auth.getSession()` for authenticated routes, attaches `Authorization: Bearer <token>`, parses `{ error }` JSON into thrown `Error`s.
  - Exports typed wrappers: `listStories`, `getStory`, `generateStoryPart`, `setStoryPublic`, `deleteStory`, `getPublicStory`, `startChapterVideo`, `getChapterVideoStatus`.
- **Routes:**
  - `src/routes/_app/story.$storyId.tsx`: Load story client-side (avoiding SSR 401 since Supabase session lives in browser storage — show a clean spinner while fetching, handle 404).
  - `src/routes/share.$storyId.tsx`: Call `getPublicStory` via `fetch` against `VITE_API_URL` (works in both browser and SSR; falls back cleanly to `404`).
- **Story Workspace & Read-Only Memory Sheet (`src/components/memory-sheet.tsx`):**
  - Header adds a **Memory** button (`Brain` icon) next to **Export**, opening a right-hand `Sheet`.
  - Header subtitle shows e.g. `8 parts remembered · 3 indexed for recall`.
  - `Sheet` sections (all read-only):
    - **Recap** (plus *"Through chapter X"* or calm empty state before Chapter 6).
    - **Characters** (name, role, appearance, status — omitting blank subfields).
    - **Places & Rules** (name + description).
    - **Open Threads** (bulleted list).
    - Footer status: *"X of Y chapters indexed for semantic recall"*.
  - Chapter cards with non-empty `recalled_parts` display a muted inline pill: `Recalled Ch. 1, Ch. 3`.
- **Legacy server functions:** Remove/retire `src/lib/story.functions.ts` imports across components once everything runs through `src/lib/api.ts`. (Keep `src/lib/story.functions.ts` deletion or deprecation cleanly handled during implementation so nothing dead lingers.)

### 5.11 Deployment & CI

- **Go API on Render (`backend/Dockerfile` + `render.yaml`):**
  - Multi-stage Docker build: `golang:1.26-alpine` compiles a static binary (`CGO_ENABLED=0`), copied into `alpine:3.21` with `ca-certificates` running as a non-root user.
  - Server binds `":" + cfg.Port` (respects Render's injected `PORT`; defaults to `8081` locally).
  - `render.yaml` defines a Docker web service (`rootDir: backend`, `healthCheckPath: /healthz`) with secret env vars marked `sync: false` (`DATABASE_URL`, `SUPABASE_URL`, `SUPABASE_PUBLISHABLE_KEY`, `AI_BASE_URL`, `AI_API_KEY`, `AI_CHAT_MODEL`, `AI_EMBEDDING_MODEL`, `AI_EMBEDDING_DIMENSIONS`, `CORS_ORIGINS`, `FAL_KEY`).
  - *Free-tier caveat:* Render free instances can spin down when idle (~30–50s cold start, and an in-flight video goroutine could be interrupted on restart); the UI's existing `Retry` button recovers failed/stale videos.
- **Frontend on GitHub Pages (`.github/workflows/pages.yaml`):**
  - Pass `VITE_API_URL: ${{ vars.VITE_API_URL }}`, `VITE_SUPABASE_URL: ${{ vars.VITE_SUPABASE_URL }}`, and `VITE_SUPABASE_PUBLISHABLE_KEY: ${{ vars.VITE_SUPABASE_PUBLISHABLE_KEY }}` into the build step so deployed builds call the Render backend instead of `http://localhost:8081`.
  - Set `CORS_ORIGINS` on Render to include the GitHub Pages origin (e.g., `https://abhintr2006.github.io` or `https://toxicbishop.github.io`, matching wherever Pages is served) alongside `http://localhost:8080`.
- **CI (`.github/workflows/ci.yaml`):**
  - Add a parallel `backend` job running `go vet ./...`, `go test ./...`, and `go build ./cmd/server` inside `backend/` with Go 1.26.
- **Cloudflare Worker workflow (`.github/workflows/deploy-cloudflare.yaml`):**
  - Remove this workflow since the app is moving to **GitHub Pages (static SPA) + Render (Go API)**.

## 6. Calls Made by Me (for Review)
- **Retire `deploy-cloudflare.yaml`:** Removed because frontend deploys to GitHub Pages and backend deploys to Render (avoids keeping a dead/confusing second backend deploy path).
- **Render Blueprint (`render.yaml`) + multi-stage Dockerfile:** Uses `golang:1.26-alpine` → `alpine:3.21` non-root runtime with `healthCheckPath: /healthz` and `sync: false` secrets.
- **Go module & dependencies:** Go `1.26` stdlib `net/http` `ServeMux` + `pgx/v5` + `pgvector-go` + `joho/godotenv` — minimal, idiomatic stack.
- **Dev ports:** Frontend stays on `:8080`; Go backend defaults to `:8081` (configurable via `PORT`).
- **Auth check strategy:** Validate tokens via `GET ${SUPABASE_URL}/auth/v1/user` with a 60s SHA-256-keyed in-memory cache (avoids requiring `SUPABASE_JWT_SECRET`).
- **Async video polling:** Porting fal.ai rendering into a Go goroutine (`202` + `GET /api/parts/{partId}/video`) is included now because Go makes it ~25 lines and immediately eliminates 5-minute hung HTTP requests.
- **Public-story DB exposure trade-off:** `match_story_parts` is owner-locked in SQL, while `summary`/`memory`/`embedding`/`recalled_parts` stay on `stories`/`story_parts` (strictly omitted from Go's `/api/public/stories/{id}` response).
- **Default AI endpoint/models:** Env defaults point consistently to Gemini's OpenAI-compatible URL (`gemini-2.5-flash` + `gemini-embedding-001` at `1536` dims); `backend/.env.example` documents OpenAI/OpenRouter/Ollama overrides cleanly.
- **RAG & backfill defaults:** Top `3` older chapters, min cosine similarity `0.35`, excluding the last `5` verbatim chapters; up to `3` un-indexed older chapters backfilled per turn; `recalled_parts` stored for UI transparency.

## 7. Left to the Builder
- Exact file/package naming tweaks inside `backend/internal/` if Go conventions favor slight adjustments.
- Exact visual styling of `MemorySheet` and `Recalled Ch. X` pills matching Lorebook's midnight-library / warm-gold theme.
- Optional click-to-scroll when clicking a `Recalled Ch. X` badge.
- Optional `UNIQUE (story_id, part_index)` constraint in the migration after checking existing rows.
- Whether to include a root `Makefile` or `pnpm` helper script to run Go tests/server conveniently.
- Unit tests in Go (`internal/memory`, `internal/ai` JSON/fence parsing, `internal/auth` cache) and TypeScript (`api.ts` error handling / formatting).
