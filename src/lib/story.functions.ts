import { createServerFn } from "@tanstack/react-start";
import { z } from "zod";
import { requireSupabaseAuth } from "@/integrations/supabase/auth-middleware";
import { attachSupabaseAuth } from "@/integrations/supabase/client-auth-middleware";
import { supabaseAdmin } from "@/integrations/supabase/client.server";

const generateInput = z.object({
  storyId: z.string().uuid().nullable(),
  userInput: z.string().min(1).max(2000),
});

const idInput = z.object({ storyId: z.string().uuid() });
const togglePublicInput = z.object({
  storyId: z.string().uuid(),
  isPublic: z.boolean(),
});
const partIdInput = z.object({ partId: z.string().uuid() });

async function callAI(systemPrompt: string, userPrompt: string) {
  const apiKey = process.env.LOVABLE_API_KEY;
  if (!apiKey) throw new Error("AI is not configured");
  const res = await fetch("https://ai.gateway.lovable.dev/v1/chat/completions", {
    method: "POST",
    headers: { Authorization: `Bearer ${apiKey}`, "Content-Type": "application/json" },
    body: JSON.stringify({
      model: "google/gemini-3-flash-preview",
      messages: [
        { role: "system", content: systemPrompt },
        { role: "user", content: userPrompt },
      ],
    }),
  });
  if (!res.ok) {
    if (res.status === 429) throw new Error("Rate limit exceeded. Please wait a moment.");
    if (res.status === 402) throw new Error("AI credits exhausted.");
    const t = await res.text();
    console.error("AI error", res.status, t);
    throw new Error("AI generation failed");
  }
  const json = await res.json();
  return (json.choices?.[0]?.message?.content as string) ?? "";
}

async function extractCharacters(fullStory: string): Promise<string[]> {
  try {
    const txt = await callAI(
      "You extract named characters from prose. Reply ONLY with a comma-separated list of unique proper-noun character names actually present (max 10). No explanations. If none, reply NONE.",
      fullStory.slice(-6000),
    );
    if (!txt || txt.trim().toUpperCase().startsWith("NONE")) return [];
    return txt
      .split(/[,\n]/)
      .map((s) => s.trim().replace(/^[-*•]\s*/, ""))
      .filter((s) => s && s.length < 60 && /[A-Za-z]/.test(s))
      .slice(0, 10);
  } catch {
    return [];
  }
}

export const generateStoryPart = createServerFn({ method: "POST" })
  .middleware([attachSupabaseAuth, requireSupabaseAuth])
  .validator((d) => generateInput.parse(d))
  .handler(async ({ data, context }) => {
    const { supabase, userId } = context;
    let storyId = data.storyId;
    let existingCharacters: string[] = [];
    let previousParts: { user_input: string; ai_text: string; part_index: number }[] = [];

    if (storyId) {
      const { data: story, error: sErr } = await supabase
        .from("stories")
        .select("id, characters")
        .eq("id", storyId)
        .single();
      if (sErr || !story) throw new Error("Story not found");
      existingCharacters = Array.isArray(story.characters)
        ? (story.characters as string[]).filter((c) => typeof c === "string")
        : [];
      const { data: parts, error } = await supabase
        .from("story_parts")
        .select("user_input, ai_text, part_index")
        .eq("story_id", storyId)
        .order("part_index", { ascending: false })
        .limit(5);
      if (error) throw new Error(error.message);
      previousParts = (parts ?? []).reverse();
    }

    const memoryBlock = previousParts.length
      ? previousParts
          .map(
            (p) =>
              `--- Part ${p.part_index} ---\nUser direction: ${p.user_input}\nStory: ${p.ai_text}`,
          )
          .join("\n\n")
      : "(This is the beginning of the story.)";

    const systemPrompt = `You are a master storyteller who writes vivid, immersive, multi-paragraph fiction.
You MUST maintain strict continuity with previously written parts: keep characters, names, settings, tone, and plot threads consistent.
Never restart or contradict the established story. Continue naturally from where the last part ended.
Write 2-4 rich paragraphs. Do not include meta commentary, headings, or "Part X" labels.`;

    const userPrompt = `STORY MEMORY (previous parts, oldest first):\n${memoryBlock}\n\nUSER'S NEW DIRECTION:\n${data.userInput}\n\nContinue the story now.`;

    const aiText = await callAI(systemPrompt, userPrompt);
    if (!aiText) throw new Error("Empty response from AI");

    // Create the story row only after AI generation succeeds to avoid orphaned empty stories
    if (!storyId) {
      const title = data.userInput.slice(0, 60);
      const { data: created, error } = await supabase
        .from("stories")
        .insert({ title, user_id: userId })
        .select("id")
        .single();
      if (error) throw new Error(error.message);
      storyId = created.id;
    }

    const nextIndex = previousParts.length
      ? previousParts[previousParts.length - 1].part_index + 1
      : 1;

    const { data: inserted, error: insErr } = await supabase
      .from("story_parts")
      .insert({
        story_id: storyId!,
        part_index: nextIndex,
        user_input: data.userInput,
        ai_text: aiText,
        video_status: "pending",
      })
      .select(
        "id, part_index, user_input, ai_text, created_at, video_url, video_status, video_error",
      )
      .single();
    if (insErr) throw new Error(insErr.message);

    // Refresh characters from recent chapters and preserve previously known names
    const recentStory = [...previousParts.map((p) => p.ai_text), aiText].join("\n\n");
    const extracted = await extractCharacters(recentStory);
    const seen = new Set<string>();
    const characters = [...existingCharacters, ...extracted]
      .filter((name) => {
        const key = name.trim().toLowerCase();
        if (!key || seen.has(key)) return false;
        seen.add(key);
        return true;
      })
      .slice(0, 20);
    const { error: updErr } = await supabase
      .from("stories")
      .update({ updated_at: new Date().toISOString(), characters })
      .eq("id", storyId!);
    if (updErr) {
      console.error("Failed to update story metadata", updErr.message);
    }

    return { storyId: storyId!, part: inserted, characters };
  });

export const listStories = createServerFn({ method: "GET" })
  .middleware([attachSupabaseAuth, requireSupabaseAuth])
  .handler(async ({ context }) => {
    const { supabase } = context;
    const { data, error } = await supabase
      .from("stories")
      .select("id, title, updated_at, is_public, characters")
      .order("updated_at", { ascending: false });
    if (error) throw new Error(error.message);
    return { stories: data ?? [] };
  });

export const getStory = createServerFn({ method: "POST" })
  .middleware([attachSupabaseAuth, requireSupabaseAuth])
  .validator((d) => idInput.parse(d))
  .handler(async ({ data, context }) => {
    const { supabase } = context;
    const { data: story, error } = await supabase
      .from("stories")
      .select("id, title, is_public, characters")
      .eq("id", data.storyId)
      .single();
    if (error || !story) throw new Error("Story not found");
    const { data: parts, error: pErr } = await supabase
      .from("story_parts")
      .select(
        "id, part_index, user_input, ai_text, created_at, video_url, video_status, video_error",
      )
      .eq("story_id", data.storyId)
      .order("part_index", { ascending: true });
    if (pErr) throw new Error(pErr.message);
    return { story, parts: parts ?? [] };
  });

export const deleteStory = createServerFn({ method: "POST" })
  .middleware([attachSupabaseAuth, requireSupabaseAuth])
  .validator((d) => idInput.parse(d))
  .handler(async ({ data, context }) => {
    const { data: deleted, error } = await context.supabase
      .from("stories")
      .delete()
      .eq("id", data.storyId)
      .select("id")
      .maybeSingle();
    if (error) throw new Error(error.message);
    if (!deleted) throw new Error("Story not found");
    return { ok: true };
  });

export const setStoryPublic = createServerFn({ method: "POST" })
  .middleware([attachSupabaseAuth, requireSupabaseAuth])
  .validator((d) => togglePublicInput.parse(d))
  .handler(async ({ data, context }) => {
    const { data: updated, error } = await context.supabase
      .from("stories")
      .update({ is_public: data.isPublic })
      .eq("id", data.storyId)
      .select("id")
      .maybeSingle();
    if (error) throw new Error(error.message);
    if (!updated) throw new Error("Story not found");
    return { ok: true, isPublic: data.isPublic };
  });

// Public story fetch (no auth) — uses admin client but only returns rows where is_public = true
export const getPublicStory = createServerFn({ method: "POST" })
  .validator((d) => idInput.parse(d))
  .handler(async ({ data }) => {
    const { data: story, error } = await supabaseAdmin
      .from("stories")
      .select("id, title, is_public, characters")
      .eq("id", data.storyId)
      .eq("is_public", true)
      .maybeSingle();
    if (error) throw new Error(error.message);
    if (!story) return { story: null, parts: [] };
    const { data: parts, error: pErr } = await supabaseAdmin
      .from("story_parts")
      .select(
        "id, part_index, user_input, ai_text, created_at, video_url, video_status, video_error",
      )
      .eq("story_id", data.storyId)
      .order("part_index", { ascending: true });
    if (pErr) throw new Error(pErr.message);
    return { story, parts: parts ?? [] };
  });

// ---- Video generation via fal.ai ----

async function summarizeForVideo(aiText: string, characters: string[]): Promise<string> {
  try {
    const charBlock = characters.length ? `Recurring characters: ${characters.join(", ")}.` : "";
    const summary = await callAI(
      "You write ultra-vivid 1-2 sentence cinematic video prompts for a text-to-video AI. Describe a single concrete scene from the passage: setting, mood, lighting, camera angle. Cinematic 3D rendered look. No dialog. Max 60 words.",
      `${charBlock}\n\nPASSAGE:\n${aiText.slice(0, 1500)}`,
    );
    const cleaned = summary.replace(/\n+/g, " ").trim().slice(0, 500);
    return `${cleaned} Cinematic 3D animation, photorealistic CGI, dramatic lighting, shallow depth of field, smooth camera motion.`;
  } catch {
    return `${aiText.slice(0, 200)} Cinematic 3D animation, photorealistic CGI.`;
  }
}

async function callFalVideo(prompt: string): Promise<string> {
  const FAL_KEY = process.env.FAL_KEY;
  if (!FAL_KEY) throw new Error("FAL_KEY not configured");

  const submitRes = await fetch("https://queue.fal.run/fal-ai/wan/v2.2-5b/text-to-video", {
    method: "POST",
    headers: {
      Authorization: `Key ${FAL_KEY}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      prompt,
      num_frames: 81,
      resolution: "720p",
      aspect_ratio: "16:9",
      enable_safety_checker: true,
    }),
  });

  if (!submitRes.ok) {
    const t = await submitRes.text();
    console.error("fal submit error", submitRes.status, t);
    throw new Error(`fal.ai submit failed (${submitRes.status})`);
  }
  const submitJson = (await submitRes.json()) as {
    request_id: string;
    status_url: string;
    response_url: string;
  };
  const { status_url, response_url } = submitJson;

  const deadline = Date.now() + 5 * 60 * 1000;
  let completed = false;
  while (Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 4000));
    const statusRes = await fetch(status_url, {
      headers: { Authorization: `Key ${FAL_KEY}` },
    });
    if (!statusRes.ok) continue;
    const status = (await statusRes.json()) as { status: string };
    if (status.status === "COMPLETED") {
      completed = true;
      break;
    }
    if (status.status === "FAILED") throw new Error("fal.ai video generation failed");
  }
  if (!completed) {
    throw new Error("fal.ai video generation timed out");
  }

  const finalRes = await fetch(response_url, {
    headers: { Authorization: `Key ${FAL_KEY}` },
  });
  if (!finalRes.ok) throw new Error("fal.ai result fetch failed");
  const result = (await finalRes.json()) as { video?: { url: string } };
  if (!result.video?.url) throw new Error("fal.ai returned no video URL");
  return result.video.url;
}

export const generateChapterVideo = createServerFn({ method: "POST" })
  .middleware([attachSupabaseAuth, requireSupabaseAuth])
  .validator((d) => partIdInput.parse(d))
  .handler(async ({ data, context }) => {
    const { supabase } = context;

    const { data: part, error } = await supabase
      .from("story_parts")
      .select("id, ai_text, story_id, video_status, video_url")
      .eq("id", data.partId)
      .single();
    if (error || !part) throw new Error("Chapter not found");
    if (part.video_url && part.video_status === "ready") {
      return { videoUrl: part.video_url, status: "ready" as const };
    }

    const { data: story } = await supabase
      .from("stories")
      .select("characters")
      .eq("id", part.story_id)
      .single();
    const characters = Array.isArray(story?.characters) ? (story!.characters as string[]) : [];

    const { error: procErr } = await supabase
      .from("story_parts")
      .update({ video_status: "processing", video_error: null })
      .eq("id", part.id);
    if (procErr) throw new Error(procErr.message);

    try {
      const prompt = await summarizeForVideo(part.ai_text, characters);
      const videoUrl = await callFalVideo(prompt);
      const { error: readyErr } = await supabase
        .from("story_parts")
        .update({ video_url: videoUrl, video_status: "ready", video_error: null })
        .eq("id", part.id);
      if (readyErr) throw new Error(readyErr.message);
      return { videoUrl, status: "ready" as const };
    } catch (e) {
      const msg = e instanceof Error ? e.message : "Video generation failed";
      await supabase
        .from("story_parts")
        .update({ video_status: "failed", video_error: msg })
        .eq("id", part.id);
      throw new Error(msg, { cause: e });
    }
  });
