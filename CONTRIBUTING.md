# Contributing to Mnemos

Thank you for your interest in contributing to **Mnemos** (`story-weaver-ai`).

By participating in this project, you agree to abide by our
[Code of Conduct](CODE_OF_CONDUCT.md).

## Reporting Bugs & Suggesting Features

- Check [existing issues](https://github.com/abhintr2006/story-weaver-ai/issues)
  before opening a new one.
- For bugs, include steps to reproduce, expected vs. actual behavior, and any
  relevant error logs (with secrets removed).
- For **security vulnerabilities**, please do **not** open a public issue —
  follow [SECURITY.md](SECURITY.md) instead.

## Local Development Setup

### Requirements

- Node.js 20+ (24 recommended)
- [pnpm](https://pnpm.io/) (matching the `packageManager` field in `package.json`)
- Access to a Supabase / Lovable Cloud project and API credentials (see
  [README.md](README.md#configuration))

### Steps

```bash
git clone https://github.com/abhintr2006/story-weaver-ai.git
cd story-weaver-ai
pnpm install
pnpm run dev
```

Never commit secrets such as `SUPABASE_SERVICE_ROLE_KEY`, `LOVABLE_API_KEY`, or
`FAL_KEY`, and never prefix server-only keys with `VITE_`.

## Making Changes

1. Create a branch from `master`:
   ```bash
   git checkout -b feat/your-short-description
   ```
2. Keep changes focused and minimal. Do not manually edit generated files such
   as `src/routeTree.gen.ts` or `src/integrations/supabase/types.ts`.
3. Follow the existing TypeScript, React, Tailwind CSS, and Prettier conventions
   configured in `eslint.config.js` and `.prettierrc`.
4. Run checks before opening a pull request:
   ```bash
   pnpm exec tsc --noEmit
   pnpm run build
   pnpm run lint
   pnpm audit
   ```
   *(Note: some UI scaffold files and existing hooks may currently surface
   ESLint 10 / `react-hooks` warnings or CRLF formatting differences on Windows —
   ensure your changes do not introduce new errors.)*

## Submitting a Pull Request

1. Push your branch to your fork (or branch if you have write access).
2. Open a pull request against `master` at
   <https://github.com/abhintr2006/story-weaver-ai/pulls>.
3. Describe what changed, why, and how you tested it.
4. Keep commits clear and concise.

## License

By contributing to this repository, you agree that your contributions will be
licensed under the [MIT License](LICENSE).
