# Database & RLS

Lorebook stores stories and chapters in **Supabase Postgres** (schema defined under `supabase/migrations/`, TypeScript types in `src/integrations/supabase/types.ts`).

## Entity Relationship Diagram

```mermaid
erDiagram
  stories ||--o{ story_parts : "has chapters (ON DELETE CASCADE)"

  stories {
    uuid id PK
    uuid user_id
    text title
    boolean is_public
    jsonb characters
    timestamptz created_at
    timestamptz updated_at
  }

  story_parts {
    uuid id PK
    uuid story_id FK
    integer part_index
    text user_input
    text ai_text
    text video_url
    text video_status
    text video_error
    timestamptz created_at
  }
```

## Indexes

- `idx_stories_user` on `stories(user_id)`
- `idx_story_parts_story` on `story_parts(story_id, part_index)`

## Migration History

| Migration | Summary |
| --- | --- |
| `20260429041314_99462b2f-f8a1-4c45-a466-1cb34ca28955.sql` | Creates `stories` and `story_parts`, indexes, enables RLS with initial permissive policies |
| `20260429042208_31594cb2-4f96-4cfd-a98e-12abbbb8089f.sql` | Adds `user_id`, `is_public`, `characters`; replaces permissive policies with owner-scoped and public-read RLS policies |
| `20260429043655_2a0b80aa-1c0e-4f21-a905-2792479e2242.sql` | Adds `video_url`, `video_status` (default `'pending'`), and `video_error` to `story_parts` |

## Row Level Security (RLS) Policies

### `stories`

| Operation | Policy | Rule |
| --- | --- | --- |
| `SELECT` | Owners read their stories | `auth.uid() = user_id` |
| `SELECT` | Anyone reads public stories | `is_public = true` |
| `INSERT` | Owners insert stories | `WITH CHECK (auth.uid() = user_id)` |
| `UPDATE` | Owners update their stories | `auth.uid() = user_id` |
| `DELETE` | Owners delete their stories | `auth.uid() = user_id` |

### `story_parts`

All `story_parts` policies scope access through the parent `stories` row (`EXISTS (SELECT 1 FROM public.stories s WHERE s.id = story_parts.story_id ...)`):

- **Owners** (`s.user_id = auth.uid()`): `SELECT`, `INSERT`, `UPDATE`, `DELETE`
- **Anyone**: `SELECT` only when parent story has `s.is_public = true`

Public share pages (`/share/$storyId`) query through `supabaseAdmin` in `getPublicStory`, explicitly filtering `.eq("is_public", true)`.

## Chapter Video Lifecycle

```mermaid
stateDiagram-v2
  [*] --> pending : "story_parts row inserted"
  pending --> processing : "generateChapterVideo starts"
  processing --> ready : "fal.ai returns video.url"
  processing --> failed : "API error / missing key / exception"
  failed --> processing : "User clicks Retry"
  ready --> [*]
```
