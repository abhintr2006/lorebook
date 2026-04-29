
CREATE TABLE public.stories (
  id UUID NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
  title TEXT NOT NULL DEFAULT 'Untitled Story',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE public.story_parts (
  id UUID NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
  story_id UUID NOT NULL REFERENCES public.stories(id) ON DELETE CASCADE,
  part_index INTEGER NOT NULL,
  user_input TEXT NOT NULL,
  ai_text TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_story_parts_story ON public.story_parts(story_id, part_index);

ALTER TABLE public.stories ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.story_parts ENABLE ROW LEVEL SECURITY;

CREATE POLICY "public read stories" ON public.stories FOR SELECT USING (true);
CREATE POLICY "public insert stories" ON public.stories FOR INSERT WITH CHECK (true);
CREATE POLICY "public update stories" ON public.stories FOR UPDATE USING (true);
CREATE POLICY "public delete stories" ON public.stories FOR DELETE USING (true);

CREATE POLICY "public read parts" ON public.story_parts FOR SELECT USING (true);
CREATE POLICY "public insert parts" ON public.story_parts FOR INSERT WITH CHECK (true);
CREATE POLICY "public update parts" ON public.story_parts FOR UPDATE USING (true);
CREATE POLICY "public delete parts" ON public.story_parts FOR DELETE USING (true);
