import { createServerFn } from "@tanstack/react-start";
import { z } from "zod";
import { supabaseAdmin } from "@/integrations/supabase/client.server";

const generateInput = z.object({
  storyId: z.string().uuid().nullable(),
  userInput: z.string().min(1).max(2000),
});

export const generateStoryPart = createServerFn({ method: "POST" })
  .inputValidator((data) => generateInput.parse(data))
  .handler(async ({ data }) => {
    const apiKey = process.env.LOVABLE_API_KEY;
    if (!apiKey) throw new Error("LOVABLE_API_KEY not configured");

    let storyId = data.storyId;
    let previousParts: { user_input: string; ai_text: string; part_index: number }[] = [];

    if (storyId) {
      const { data: parts, error } = await supabaseAdmin
        .from("story_parts")
        .select("user_input, ai_text, part_index")
        .eq("story_id", storyId)
        .order("part_index", { ascending: false })
        .limit(5);
      if (error) throw new Error(error.message);
      previousParts = (parts ?? []).reverse();
    } else {
      const title = data.userInput.slice(0, 60);
      const { data: created, error } = await supabaseAdmin
        .from("stories")
        .insert({ title })
        .select("id")
        .single();
      if (error) throw new Error(error.message);
      storyId = created.id;
    }

    const memoryBlock = previousParts.length
      ? previousParts
          .map(
            (p, i) =>
              `--- Part ${p.part_index} ---\nUser direction: ${p.user_input}\nStory: ${p.ai_text}`,
          )
          .join("\n\n")
      : "(This is the beginning of the story.)";

    const systemPrompt = `You are a master storyteller who writes vivid, immersive, multi-paragraph fiction.
You MUST maintain strict continuity with previously written parts: keep characters, names, settings, tone, and plot threads consistent.
Never restart or contradict the established story. Continue naturally from where the last part ended.
Write 2-4 rich paragraphs. Do not include meta commentary, headings, or "Part X" labels.`;

    const userPrompt = `STORY MEMORY (previous parts, oldest first):\n${memoryBlock}\n\nUSER'S NEW DIRECTION:\n${data.userInput}\n\nContinue the story now.`;

    const res = await fetch("https://ai.gateway.lovable.dev/v1/chat/completions", {
      method: "POST",
      headers: {
        Authorization: `Bearer ${apiKey}`,
        "Content-Type": "application/json",
      },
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
      if (res.status === 402) throw new Error("AI credits exhausted. Please add credits.");
      const txt = await res.text();
      console.error("AI gateway error", res.status, txt);
      throw new Error("AI generation failed");
    }

    const json = await res.json();
    const aiText: string = json.choices?.[0]?.message?.content ?? "";
    if (!aiText) throw new Error("Empty response from AI");

    const nextIndex = previousParts.length
      ? previousParts[previousParts.length - 1].part_index + 1
      : 1;

    const { data: inserted, error: insErr } = await supabaseAdmin
      .from("story_parts")
      .insert({
        story_id: storyId!,
        part_index: nextIndex,
        user_input: data.userInput,
        ai_text: aiText,
      })
      .select("id, part_index, user_input, ai_text, created_at")
      .single();
    if (insErr) throw new Error(insErr.message);

    await supabaseAdmin
      .from("stories")
      .update({ updated_at: new Date().toISOString() })
      .eq("id", storyId!);

    return { storyId: storyId!, part: inserted };
  });
