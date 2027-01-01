# Security Policy

## Supported Versions

Security fixes are applied to the latest state of the default branch:

| Branch / Version | Supported |
| --- | --- |
| `master` (latest) | :white_check_mark: |
| Older commits | :x: |

## Reporting a Vulnerability

Please **do not** report security vulnerabilities through public GitHub issues,
discussions, or pull requests.

Instead, report them privately using one of the following channels:

1. **GitHub Private Vulnerability Reporting** (preferred):
   <https://github.com/abhintr2006/story-weaver-ai/security/advisories/new>
2. **Email:** **abhintr13@gmail.com**

Please include:

- A clear description of the vulnerability and its potential impact
- Steps to reproduce or a minimal proof of concept
- Affected files, endpoints, or configuration (if known)
- Any suggested fix or mitigation (optional)

### Response Expectations

- You should receive an acknowledgment within **48–72 hours**.
- Confirmed vulnerabilities will be prioritized and patched on `master` as soon
  as feasible.
- Please allow reasonable time for a fix and disclosure coordination before
  publishing details publicly.

## Security Considerations for Contributors & Deployers

- **Secrets:** Never commit or expose `SUPABASE_SERVICE_ROLE_KEY`,
  `LOVABLE_API_KEY`, or `FAL_KEY` in client code, `VITE_*` variables, logs, or
  pull requests.
- **Database access:** Authenticated operations should use the user-scoped
  Supabase client with Row Level Security (RLS) enforced. Only server-side
  operations that explicitly verify access (such as fetching stories where
  `is_public = true`) should use `supabaseAdmin`.
- **Dependencies:** Security alerts are monitored via Dependabot and CodeQL.
  Run `pnpm audit` before submitting dependency updates.
