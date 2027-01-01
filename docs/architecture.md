# Architecture

Lorebook is a full-stack TypeScript app built with **TanStack Start**, **TanStack Router**, **React 19**, and **Tailwind CSS 4**, deployed on **Cloudflare Workers** via Nitro.

## System Overview

```mermaid
flowchart TB
  User["Writer / Reader (Browser)"]

  subgraph App["TanStack Start App (Cloudflare Workers)"]
    Routes["Routes (src/routes)"]
    UI["StoryWorkspace & AppSidebar"]
    AuthMW["Bearer Auth Middleware"]
    SF["Server Functions (src/lib/story.functions.ts)"]
  end

  subgraph Data["Supabase / Lovable Cloud"]
    SBAuth["Supabase Auth"]
    DB[("Postgres + RLS")]
  end

  subgraph AI["External AI Services"]
    Gateway["Lovable AI Gateway (gemini-3-flash-preview)"]
    Fal["fal.ai Queue (wan/v2.2-5b/text-to-video)"]
  end

  User --> Routes
  Routes --> UI
  UI -->|"Sign in / Sign up"| SBAuth
  UI -->|"createServerFn + Bearer JWT"| AuthMW
  AuthMW -->|"getClaims(token)"| SBAuth
  AuthMW --> SF
  Routes -->|"Public share (no auth)"| SF
  SF -->|"User client (RLS) / Admin client (public share)"| DB
  SF -->|"Story text, character extraction, video prompt"| Gateway
  SF -->|"Submit + poll 3D video render"| Fal
```

## Route Map

| Path | Route File | Auth | Purpose |
| --- | --- | --- | --- |
| `/auth` | `src/routes/auth.tsx` | Public | Email/password sign-in and sign-up tabs |
| `/` | `src/routes/_app/index.tsx` | Protected (`_app`) | Start a new story inside `StoryWorkspace` |
| `/story/$storyId` | `src/routes/_app/story.$storyId.tsx` | Protected (`_app`) | Load and continue an existing story |
| `/share/$storyId` | `src/routes/share.$storyId.tsx` | Public | Read-only view for stories with `is_public = true` |

Protected routes sit under the `_app` layout (`src/routes/_app.tsx`), which wraps content in `SidebarProvider` + `AppSidebar`. Library refreshes after story creation or updates are signaled with a custom `lorebook:refresh-library` window event.

## Server Functions (`src/lib/story.functions.ts`)

| Function | Method | Auth | Client Used | Description |
| --- | --- | --- | --- | --- |
| `generateStoryPart` | `POST` | Required | User (`RLS`) | Creates story (if new), loads last 5 chapters, generates next chapter, inserts row, extracts characters |
| `listStories` | `GET` | Required | User (`RLS`) | Lists authenticated user's stories ordered by `updated_at DESC` |
| `getStory` | `POST` | Required | User (`RLS`) | Fetches a story and all its chapters ordered by `part_index ASC` |
| `deleteStory` | `POST` | Required | User (`RLS`) | Deletes a story (chapters cascade) |
| `setStoryPublic` | `POST` | Required | User (`RLS`) | Toggles `stories.is_public` |
| `getPublicStory` | `POST` | None | `supabaseAdmin` | Reads a story and its parts only where `is_public = true` |
| `generateChapterVideo` | `POST` | Required | User check + `supabaseAdmin` update | Summarizes chapter into a cinematic prompt, submits & polls fal.ai, saves `video_url` / status |

## Authentication Flow

Client-side auth sessions are stored via `brokeredPreviewStorage()` (`src/integrations/supabase/previewAuthStorage.ts`), which brokers sessions over `postMessage` inside Lovable preview iframes and falls back to `localStorage` otherwise.

```mermaid
sequenceDiagram
  participant C as Browser Client
  participant M as attachSupabaseAuth (client)
  participant S as requireSupabaseAuth (server)
  participant A as Supabase Auth
  participant D as Postgres (RLS)

  C->>M: Invoke server function
  M->>C: supabase.auth.getSession()
  M->>S: Request + Authorization: Bearer <token>
  S->>A: supabase.auth.getClaims(token)
  A-->>S: claims (sub = userId)
  S->>D: Query with user-scoped Supabase client
  D-->>S: Rows allowed by RLS policies
  S-->>C: Response JSON
```

## Story & Chapter Video Generation Flow

```mermaid
sequenceDiagram
  participant W as StoryWorkspace
  participant SF as generateStoryPart
  participant VF as generateChapterVideo
  participant DB as Postgres
  participant AI as Lovable AI Gateway
  participant F as fal.ai Queue

  W->>SF: { storyId | null, userInput }
  alt Existing story
    SF->>DB: Select story + last 5 story_parts
  else New story
    SF->>DB: Insert stories row (title = userInput[0..60])
  end
  SF->>AI: System prompt + 5-part memory + direction
  AI-->>SF: Generated prose (2-4 paragraphs)
  SF->>DB: Insert story_parts (video_status = "pending")
  SF->>AI: Extract up to 10 character names
  AI-->>SF: Character list
  SF->>DB: Update stories (updated_at, characters)
  SF-->>W: { storyId, part, characters }

  W--)VF: Background call { partId }
  VF->>DB: Set video_status = "processing"
  VF->>AI: Summarize passage into <=60w video prompt
  AI-->>VF: Cinematic 3D prompt
  VF->>F: POST /fal-ai/wan/v2.2-5b/text-to-video
  loop Poll every 4s (up to 5 min)
    VF->>F: GET status_url
  end
  VF->>F: GET response_url
  F-->>VF: { video: { url } }
  VF->>DB: Save video_url, video_status = "ready"
  VF-->>W: { videoUrl, status: "ready" }
```

> **Note:** On errors during video generation, `video_status` is set to `"failed"` with `video_error` populated, and the UI shows a **Retry** button.
