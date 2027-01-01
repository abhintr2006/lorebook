# Development & Deployment

## Prerequisites

- **Node.js** 20+ (24 recommended)
- **pnpm** (`packageManager` in `package.json` pins `pnpm@12.31.0`)
- Supabase / Lovable Cloud credentials and external API keys

## Local Setup

```bash
git clone https://github.com/abhintr2006/lorebook.git
cd lorebook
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

### Automated Cloudflare Workers Deployment

`.github/workflows/deploy-cloudflare.yaml` deploys the full-stack Worker (including SSR and `src/lib/story.functions.ts`) whenever `CLOUDFLARE_API_TOKEN` is configured. Until those secrets are added, the job safely skips with a notice.

1. Add repository secrets under **Settings → Secrets and variables → Actions**:
   - `CLOUDFLARE_API_TOKEN` (Workers Scripts Edit permission)
   - `CLOUDFLARE_ACCOUNT_ID`
2. Configure Worker runtime secrets (once) via Wrangler:
   ```bash
   npx wrangler secret put SUPABASE_URL
   npx wrangler secret put SUPABASE_PUBLISHABLE_KEY
   npx wrangler secret put SUPABASE_SERVICE_ROLE_KEY
   npx wrangler secret put LOVABLE_API_KEY
   npx wrangler secret put FAL_KEY
   ```

## Known Technical Caveats

- **SSR auth vs. `localStorage`:** `_app.tsx` calls `supabase.auth.getSession()` in `beforeLoad`, while `previewAuthStorage()` returns `undefined` on the server. SSR therefore sees no session on protected routes.
- **Synchronous video polling:** `callFalVideo` in `src/lib/story.functions.ts` polls fal.ai inside a single request for up to 5 minutes (now throwing an explicit timeout error on expiry), which can still hit serverless/worker request timeouts on long renders.
- **Schema constraints:** `story_parts` does not yet have a `UNIQUE (story_id, part_index)` constraint or a `CHECK` constraint on `video_status`.
- **TypeScript & peer check:** `typescript` is pinned to `6.0.3` because `typescript-eslint@8.79.0` requires `<6.1.0`; deprecated transitive `tsconfck@3.1.6` warns about `typescript ^5.0.0`.
