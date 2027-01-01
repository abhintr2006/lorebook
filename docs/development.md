# Development & Deployment

## Prerequisites

- **Node.js** 20+ (24 recommended)
- **pnpm** (`packageManager` in `package.json` pins `pnpm@12.31.0`)
- Supabase / Lovable Cloud credentials and external API keys

## Local Setup

```bash
git clone https://github.com/abhintr2006/story-weaver-ai.git
cd story-weaver-ai
pnpm install
pnpm run dev
```

`pnpm-workspace.yaml` allows `workerd`'s postinstall build script (required by Cloudflare's Vite plugin) and pins an override for `ws` (`>=8.0.0 <8.23.4` → `^8.23.4`).

## Scripts

| Command | Action |
| --- | --- |
| `pnpm run dev` | Starts Vite development server (`@lovable.dev/vite-tanstack-config`) |
| `pnpm run build` | Builds client, SSR, and Cloudflare Nitro bundle into `.output/` |
| `pnpm run preview` | Previews the production build locally |
| `pnpm run lint` | Runs ESLint across the repository |
| `pnpm run format` | Runs Prettier (`--write .`) |
| `pnpm exec tsc --noEmit` | Typechecks without emitting files |
| `pnpm audit` | Checks dependencies for known vulnerabilities |

## Environment Variables

| Variable | Exposure | Used By |
| --- | --- | --- |
| `SUPABASE_URL` | Server (+ `VITE_SUPABASE_URL` client) | Supabase SSR & admin clients |
| `SUPABASE_PUBLISHABLE_KEY` | Server (+ `VITE_SUPABASE_PUBLISHABLE_KEY` client) | User-scoped Supabase client |
| `SUPABASE_SERVICE_ROLE_KEY` | **Server only** | `supabaseAdmin` (`getPublicStory`, video status updates) |
| `LOVABLE_API_KEY` | **Server only** | Lovable AI Gateway (`google/gemini-3-flash-preview`) |
| `FAL_KEY` | **Server only** | fal.ai video queue (`fal-ai/wan/v2.2-5b/text-to-video`) |

Never prefix server-only keys with `VITE_` or commit them to source control.

## Build & Deployment

```mermaid
flowchart LR
  Src["src/ (React 19 + TanStack Start)"] --> Vite["Vite 8 + @lovable.dev/vite-tanstack-config"]
  Vite --> Client[".output/public (static assets)"]
  Vite --> Nitro["Nitro 3 (cloudflare-module preset)"]
  Nitro --> Server[".output/server (Worker entry)"]
  Server --> Deploy["Cloudflare Workers (npx nitro deploy --prebuilt)"]
```

Wrangler configuration lives in `wrangler.jsonc`. During build, Nitro generates `.output/server/wrangler.json` and `.wrangler/deploy/config.json` automatically.

## Known Technical Caveats

- **SSR auth vs. `localStorage`:** `_app.tsx` calls `supabase.auth.getSession()` in `beforeLoad`, while `previewAuthStorage()` returns `undefined` on the server. SSR therefore sees no session on protected routes.
- **Synchronous video polling:** `callFalVideo` in `src/lib/story.functions.ts` polls fal.ai inside a single request for up to 5 minutes, which can hit serverless/worker timeouts and leave `video_status` stuck in `"processing"`.
- **Toast container scope:** Sonner's `<Toaster />` is currently mounted only in `src/routes/auth.tsx`, not in `__root.tsx`, so toasts on `/`, `/story/$storyId`, and the sidebar do not render yet.
- **Character extraction window:** `extractCharacters` runs against the last 5 retrieved chapters (sliced to the last 6,000 characters), so characters introduced earlier can drop out of `stories.characters`.
- **Schema constraints:** `story_parts` does not yet have a `UNIQUE (story_id, part_index)` constraint or a `CHECK` constraint on `video_status`.
- **TypeScript & peer check:** `typescript` is pinned to `6.0.3` because `typescript-eslint@8.79.0` requires `<6.1.0`; deprecated transitive `tsconfck@3.1.6` warns about `typescript ^5.0.0`.
- **ESLint 10 on Windows:** Running `pnpm run lint` reports CRLF line-ending errors from Prettier plus a few new `eslint-plugin-react-hooks@7` / `preserve-caught-error` violations in existing source and UI scaffold files.
