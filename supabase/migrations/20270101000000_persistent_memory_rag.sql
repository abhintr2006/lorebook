CREATE EXTENSION IF NOT EXISTS vector;

ALTER TABLE public.stories
  ADD COLUMN IF NOT EXISTS summary TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS summary_through_part INTEGER NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS memory JSONB NOT NULL DEFAULT '{"characters":[],"locations":[],"threads":[]}'::jsonb;

ALTER TABLE public.story_parts
  ADD COLUMN IF NOT EXISTS embedding vector(1536),
  ADD COLUMN IF NOT EXISTS recalled_parts INTEGER[] NOT NULL DEFAULT '{}'::integer[];

CREATE INDEX IF NOT EXISTS idx_story_parts_embedding
  ON public.story_parts
  USING hnsw (embedding vector_cosine_ops)
  WHERE embedding IS NOT NULL;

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
