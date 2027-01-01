# Lorebook

**AI-assisted storytelling with persistent memory and cinematic chapter videos.** Lorebook lets writers guide a story chapter by chapter while the app carries recent narrative context forward.

[![React 19](https://img.shields.io/badge/React-19-149eca?logo=react&logoColor=white)](https://react.dev/)
[![TypeScript](https://img.shields.io/badge/TypeScript-6.0-3178c6?logo=typescript&logoColor=white)](https://www.typescriptlang.org/)
[![TanStack Start](https://img.shields.io/badge/TanStack-Start-ef4444)](https://tanstack.com/start)
[![Cloudflare Workers](https://img.shields.io/badge/Deploy-Cloudflare%20Workers-f38020?logo=cloudflare&logoColor=white)](https://workers.cloudflare.com/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

![Lorebook sign-in screen](public/og-image.jpg)

_Preview of Lorebook's midnight-library sign-in screen with warm-gold accents and private account access._

## Overview

Traditional one-shot story generation can lose details between prompts. Lorebook stores each chapter with its writing direction and uses the five most recent chapters as context when generating the next one. This helps keep characters, settings, and plot threads consistent while leaving the next direction in the writer's hands.

Each chapter can also receive an automatically generated 3D-style video. Video rendering is asynchronous and may take a few minutes.

## Features

- **Continuing stories:** Start a story and guide later chapters with new directions.
- **Recent-context memory:** The five latest chapters are included in the next generation request.
- **Persistent library:** Stories and chapters are saved to Lovable Cloud and remain available between visits.
- **Private accounts:** Sign-in and sign-up keep each writer's library scoped to their account.
- **Character tracking:** Named characters are extracted from generated story text and shown with the story.
- **Chapter video:** A 3D-style video render starts automatically for each new chapter; failed renders can be retried.
- **Markdown export:** Download a story, its chapter directions, and its generated text as a Markdown file.
- **Public sharing:** A story can be made public and opened from a read-only share link. Stories are private unless their owner enables sharing.
- **Responsive writing workspace:** Continue from the chapter list, use the library sidebar, and generate with `Ctrl+Enter` or `Command+Enter`.

## How it works

1. The writer submits an initial idea or a direction for the next chapter.
2. For an existing story, the app retrieves up to five recent chapters in chronological order.
3. The Lovable AI Gateway combines that context with the new direction and generates the next chapter.
4. The chapter, its direction, and its video status are saved in Lovable Cloud.
5. Character names are refreshed, and a video render is requested through fal.ai.
6. The writer can continue, export the story, or enable public sharing.

## Technology

| Area | Technology |
| --- | --- |
| UI | React 19, TypeScript, Tailwind CSS 4 |
| App framework and routing | TanStack Start and TanStack Router |
| Data and authentication | Lovable Cloud |
| Story generation and character extraction | Lovable AI Gateway, `google/gemini-3-flash-preview` |
| Chapter video generation | fal.ai, `fal-ai/wan/v2.2-5b/text-to-video` |
| Deployment configuration | Cloudflare Workers and Wrangler |
| Package manager | pnpm |

## Run locally

### Requirements

- [pnpm](https://pnpm.io/) installed
- [Go 1.26+](https://go.dev/dl/) installed (for the API server in `server/`)
- GNU `make` installed (to run everything with `make demo`)
- Access to a Supabase Postgres (`pgvector`) project and AI provider key configured in `server/.env`

#### Install `make`

- **Windows** (pick one):
  - Scoop: `scoop install make`
  - Winget: `winget install ezwinports.make`
  - Chocolatey: `choco install make`
- **macOS:**
  - Included with Xcode Command Line Tools: `xcode-select --install`
  - Or via Homebrew: `brew install make` (use `make` or `gmake`)
- **Linux:**
  - Debian / Ubuntu: `sudo apt update && sudo apt install -y make`
  - Fedora / RHEL: `sudo dnf install -y make`
  - Arch Linux: `sudo pacman -S make`

### Install and start

```bash
git clone https://github.com/abhintr2006/lorebook.git
cd lorebook
pnpm install
cp server/.env.example server/.env   # Fill in your Supabase & AI credentials
make demo
```

`make demo` starts both local services together (press `Ctrl+C` to stop both):

- **Frontend:** `http://localhost:8080`
- **Go API:** `http://localhost:8081/healthz`

*(Without a root `.env`, `scripts/demo.mjs` automatically forwards only `PORT` and `VITE_*` variables from `server/.env` to Vite on Windows, macOS, and Linux.)*

### Useful commands

```bash
make demo         # Start Go API server (8081) and Vite frontend (8080) together
make server       # Start only the Go API server
make web          # Start only the Vite frontend
make test         # Run Go vet/tests and frontend typecheck/lint
make build        # Build Go server binary and frontend production bundle
make help         # List available Make targets
pnpm run dev      # Start only the frontend development server
pnpm run build    # Create a production frontend build
pnpm run preview  # Preview the production frontend build locally
pnpm run lint     # Run ESLint
```

## Configuration

Provide credentials through a trusted local environment or the managed runtime settings. Do not commit credentials or place server-only secrets in browser-visible variables.

| Variable | Used for |
| --- | --- |
| `SUPABASE_URL` | Lovable Cloud endpoint used by server-side clients |
| `SUPABASE_PUBLISHABLE_KEY` | Authenticated data access |
| `SUPABASE_SERVICE_ROLE_KEY` | Server-only operations for public story sharing |
| `LOVABLE_API_KEY` | Story generation and character extraction through the Lovable AI Gateway |
| `FAL_KEY` | Chapter video generation |

The browser auth client can also read `VITE_SUPABASE_URL` and `VITE_SUPABASE_PUBLISHABLE_KEY` when those build-time variables are used. Never expose `SUPABASE_SERVICE_ROLE_KEY`, `LOVABLE_API_KEY`, or `FAL_KEY` to the browser.

Story writing requires the Lovable Cloud and AI Gateway configuration. Video generation additionally requires a valid fal.ai credential. Video generation is a paid third-party capability and fal.ai usage may incur charges.

## Data and privacy

- Story records belong to the authenticated account that created them.
- Stories are private by default. Enabling public sharing makes the story and its chapters available through its share link.
- Deleting a story removes its associated chapters.
- AI-generated text and video are produced by configured external services. Review their current terms and data handling before using the app with sensitive material.

## Project structure

```text
src/
  components/       Story workspace, library sidebar, and UI controls
  hooks/            Authentication state
  integrations/     Lovable Cloud client and authentication middleware
  routes/           Auth, private story, and public share pages
  lib/              Story, memory, sharing, and video server functions
supabase/
  migrations/       Lovable Cloud schema and access-policy changes
```

## Implementation note

This repository implements the prototype with TanStack Start, Lovable Cloud, the Lovable AI Gateway, and fal.ai. It does not use the FastAPI, SQLite, or OpenAI API stack described in the original project concept.

## Documentation

Detailed technical docs with Mermaid diagrams live in the [`docs/`](docs/README.md) folder:

- [Architecture & Flows](docs/architecture.md)
- [Database Schema & RLS](docs/database.md)
- [Development & Deployment](docs/development.md)

## Contributing & Community

- [Contributing Guide](CONTRIBUTING.md) — development setup, checks, and pull request workflow
- [Code of Conduct](CODE_OF_CONDUCT.md) — community expectations and enforcement
- [Security Policy](SECURITY.md) — how to report vulnerabilities privately

## License

This project is licensed under the [MIT License](LICENSE).
