import { createFileRoute } from "@tanstack/react-router";
import { useState, useEffect, useRef } from "react";
import { useServerFn } from "@tanstack/react-start";
import { generateStoryPart } from "@/server/story.functions";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { toast, Toaster } from "sonner";
import { BookOpen, Sparkles, RotateCcw, Loader2, Brain } from "lucide-react";

export const Route = createFileRoute("/")({
  component: Index,
  head: () => ({
    meta: [
      { title: "AI Story Generator with Memory" },
      {
        name: "description",
        content:
          "Craft endless tales with an AI that remembers — characters, plot and tone stay consistent across every chapter.",
      },
    ],
  }),
});

type Part = {
  id: string;
  part_index: number;
  user_input: string;
  ai_text: string;
  created_at: string;
};

function Index() {
  const generate = useServerFn(generateStoryPart);
  const [storyId, setStoryId] = useState<string | null>(null);
  const [parts, setParts] = useState<Part[]>([]);
  const [input, setInput] = useState("");
  const [loading, setLoading] = useState(false);
  const endRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [parts.length, loading]);

  const onGenerate = async () => {
    if (!input.trim()) return;
    setLoading(true);
    const userInput = input.trim();
    setInput("");
    try {
      const res = await generate({ data: { storyId, userInput } });
      setStoryId(res.storyId);
      setParts((p) => [...p, res.part as Part]);
    } catch (e) {
      const msg = e instanceof Error ? e.message : "Something went wrong";
      toast.error(msg);
      setInput(userInput);
    } finally {
      setLoading(false);
    }
  };

  const onNew = () => {
    setStoryId(null);
    setParts([]);
    setInput("");
    toast.success("Started a new story");
  };

  const isFirst = parts.length === 0;

  return (
    <div className="min-h-screen">
      <Toaster theme="dark" position="top-center" richColors />

      <header className="border-b border-border/50 backdrop-blur-sm">
        <div className="mx-auto flex max-w-4xl items-center justify-between px-6 py-5">
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-primary/10 ring-1 ring-primary/30">
              <BookOpen className="h-5 w-5 text-primary" />
            </div>
            <div>
              <h1 className="text-lg leading-none">
                <span className="text-gradient-gold">Mnemos</span>
              </h1>
              <p className="text-xs text-muted-foreground">AI Story Generator with Memory</p>
            </div>
          </div>
          <div className="flex items-center gap-2 rounded-full border border-border/60 bg-card/60 px-3 py-1.5 text-xs text-muted-foreground">
            <Brain className="h-3.5 w-3.5 text-primary" />
            {parts.length > 0 ? `${parts.length} part${parts.length > 1 ? "s" : ""} remembered` : "Memory ready"}
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-3xl px-6 py-10">
        {isFirst && (
          <section className="mb-10 text-center">
            <h2 className="text-4xl md:text-5xl">
              Tales that <span className="text-gradient-gold">remember themselves</span>
            </h2>
            <p className="mx-auto mt-4 max-w-xl text-muted-foreground">
              Begin a story. Continue it. Twist it. The AI keeps every character, place, and plot
              thread alive across chapters.
            </p>
          </section>
        )}

        <div className="space-y-6">
          {parts.map((p) => (
            <article
              key={p.id}
              className="rounded-xl border border-border/60 bg-card/70 p-6 shadow-card backdrop-blur-sm"
            >
              <div className="mb-3 flex items-center gap-2 text-xs uppercase tracking-widest text-primary/80">
                <span className="font-display">Chapter {p.part_index}</span>
                <span className="text-muted-foreground/60">— {p.user_input}</span>
              </div>
              <div className="whitespace-pre-wrap font-serif text-[1.05rem] leading-relaxed text-foreground/95">
                {p.ai_text}
              </div>
            </article>
          ))}

          {loading && (
            <div className="flex items-center justify-center gap-3 rounded-xl border border-border/40 bg-card/40 p-6 text-muted-foreground">
              <Loader2 className="h-5 w-5 animate-spin text-primary" />
              <span>Weaving the next chapter…</span>
            </div>
          )}

          <div ref={endRef} />
        </div>

        <section className="sticky bottom-4 mt-10">
          <div className="rounded-2xl border border-border bg-card/90 p-4 shadow-glow backdrop-blur-md">
            <Textarea
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
                  e.preventDefault();
                  onGenerate();
                }
              }}
              placeholder={
                isFirst
                  ? "Start a story about a lost king…"
                  : "Continue the story — add a dragon, a betrayal, a twist…"
              }
              className="min-h-24 resize-none border-0 bg-transparent text-base focus-visible:ring-0"
              disabled={loading}
            />
            <div className="mt-3 flex items-center justify-between gap-3">
              <p className="text-xs text-muted-foreground">⌘/Ctrl + Enter to generate</p>
              <div className="flex gap-2">
                <Button
                  variant="outline"
                  onClick={onNew}
                  disabled={loading || isFirst}
                  className="gap-2"
                >
                  <RotateCcw className="h-4 w-4" />
                  New Story
                </Button>
                <Button
                  onClick={onGenerate}
                  disabled={loading || !input.trim()}
                  className="gap-2 bg-primary text-primary-foreground hover:bg-primary/90"
                >
                  <Sparkles className="h-4 w-4" />
                  {isFirst ? "Begin" : "Continue"}
                </Button>
              </div>
            </div>
          </div>
        </section>
      </main>

      <footer className="mt-16 border-t border-border/40 py-6 text-center text-xs text-muted-foreground">
        Built with memory-based storytelling · Powered by Lovable AI
      </footer>
    </div>
  );
}
