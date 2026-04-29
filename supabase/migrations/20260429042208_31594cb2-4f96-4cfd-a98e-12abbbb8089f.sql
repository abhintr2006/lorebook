
-- Add ownership + sharing columns
ALTER TABLE public.stories
  ADD COLUMN user_id UUID,
  ADD COLUMN is_public BOOLEAN NOT NULL DEFAULT false,
  ADD COLUMN characters JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE INDEX idx_stories_user ON public.stories(user_id);

-- Drop old permissive policies
DROP POLICY IF EXISTS "public read stories" ON public.stories;
DROP POLICY IF EXISTS "public insert stories" ON public.stories;
DROP POLICY IF EXISTS "public update stories" ON public.stories;
DROP POLICY IF EXISTS "public delete stories" ON public.stories;

DROP POLICY IF EXISTS "public read parts" ON public.story_parts;
DROP POLICY IF EXISTS "public insert parts" ON public.story_parts;
DROP POLICY IF EXISTS "public update parts" ON public.story_parts;
DROP POLICY IF EXISTS "public delete parts" ON public.story_parts;

-- New stories policies
CREATE POLICY "Owners read their stories"
  ON public.stories FOR SELECT
  USING (auth.uid() = user_id);

CREATE POLICY "Anyone reads public stories"
  ON public.stories FOR SELECT
  USING (is_public = true);

CREATE POLICY "Owners insert stories"
  ON public.stories FOR INSERT
  WITH CHECK (auth.uid() = user_id);

CREATE POLICY "Owners update their stories"
  ON public.stories FOR UPDATE
  USING (auth.uid() = user_id);

CREATE POLICY "Owners delete their stories"
  ON public.stories FOR DELETE
  USING (auth.uid() = user_id);

-- Story parts policies (scoped through parent story)
CREATE POLICY "Owners read their parts"
  ON public.story_parts FOR SELECT
  USING (EXISTS (
    SELECT 1 FROM public.stories s
    WHERE s.id = story_parts.story_id AND s.user_id = auth.uid()
  ));

CREATE POLICY "Anyone reads parts of public stories"
  ON public.story_parts FOR SELECT
  USING (EXISTS (
    SELECT 1 FROM public.stories s
    WHERE s.id = story_parts.story_id AND s.is_public = true
  ));

CREATE POLICY "Owners insert parts"
  ON public.story_parts FOR INSERT
  WITH CHECK (EXISTS (
    SELECT 1 FROM public.stories s
    WHERE s.id = story_parts.story_id AND s.user_id = auth.uid()
  ));

CREATE POLICY "Owners update their parts"
  ON public.story_parts FOR UPDATE
  USING (EXISTS (
    SELECT 1 FROM public.stories s
    WHERE s.id = story_parts.story_id AND s.user_id = auth.uid()
  ));

CREATE POLICY "Owners delete their parts"
  ON public.story_parts FOR DELETE
  USING (EXISTS (
    SELECT 1 FROM public.stories s
    WHERE s.id = story_parts.story_id AND s.user_id = auth.uid()
  ));
