ALTER TABLE public.story_parts
  ADD COLUMN IF NOT EXISTS video_url text,
  ADD COLUMN IF NOT EXISTS video_status text NOT NULL DEFAULT 'pending',
  ADD COLUMN IF NOT EXISTS video_error text;