import { useEffect, useRef, useState } from "react";
import { useServerFn } from "@tanstack/react-start";
import { generateStoryPart, setStoryPublic, generateChapterVideo } from "@/lib/story.functions";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { Switch } from "@/components/ui/switch";
import { toast } from "sonner";
import {
  Sparkles,
  Loader2,
  Brain,
  Download,
  Link as LinkIcon,
  Users,
  Film,
  AlertTriangle,
} from "lucide-react";

export type Part = {
  id: string;
  part_index: number;
  user_input: string;
  ai_text: string;
  created_at: string;
  video_url?: string | null;
  video_status?: "pending" | "processing" | "ready" | "failed" | null;
  video_error?: string | null;
};

export type StoryMeta = {
  id: string;
  title: string;
  is_public: boolean;
  characters: string[] | null;
};

export function StoryWorkspace({
  initialStory,
  initialParts,
  onAfterGenerate,
}: {
  initialStory: StoryMeta | null;
  initialParts: Part[];
  onAfterGenerate?: (storyId: string) => void;
}) {
  const generate = useServerFn(generateStoryPart);
  const togglePublic = useServerFn(setStoryPublic);
  const genVideo = useServerFn(generateChapterVideo);
  const [story, setStory] = useState<StoryMeta | null>(initialStory);
  const [parts, setParts] = useState<Part[]>(initialParts);
  const [input, setInput] = useState("");
  const [loading, setLoading] = useState(false);
  const endRef = useRef<HTMLDivElement>(null);
  const triggeredRef = useRef<Set<string>>(new Set());

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [parts.length, loading]);

  const startVideoGen = async (partId: string, markProcessing = true) => {
    if (triggeredRef.current.has(partId)) return;
    triggeredRef.current.add(partId);
    if (markProcessing) {
      setParts((ps) => ps.map((p) => (p.id === partId ? { ...p, video_status: "processing" } : p)));
    }
    try {
      const res = await genVideo({ data: { partId } });
      setParts((ps) =>
        ps.map((p) =>
          p.id === partId ? { ...p, video_url: res.videoUrl, video_status: "ready" } : p,
        ),
      );
    } catch (e) {
      const msg = e instanceof Error ? e.message : "Video generation failed";
      setParts((ps) =>
        ps.map((p) => (p.id === partId ? { ...p, video_status: "failed", video_error: msg } : p)),
      );
      toast.error(`3D video failed: ${msg}`);
    }
  };

  // Auto-trigger video generation only for pending chapters (avoid re-submitting processing jobs)
  const pendingIds = parts
    .filter((p) => !p.video_url && (p.video_status ?? "pending") === "pending")
    .map((p) => p.id)
    .join(",");

  useEffect(() => {
    if (!pendingIds) return;
    let active = true;
    for (const partId of pendingIds.split(",")) {
      if (triggeredRef.current.has(partId)) continue;
      triggeredRef.current.add(partId);
      genVideo({ data: { partId } })
        .then((res) => {
          if (!active) return;
          setParts((ps) =>
            ps.map((p) =>
              p.id === partId ? { ...p, video_url: res.videoUrl, video_status: "ready" } : p,
            ),
          );
        })
        .catch((e) => {
          if (!active) return;
          const msg = e instanceof Error ? e.message : "Video generation failed";
          setParts((ps) =>
            ps.map((p) =>
              p.id === partId ? { ...p, video_status: "failed", video_error: msg } : p,
            ),
          );
          toast.error(`3D video failed: ${msg}`);
        });
    }
    return () => {
      active = false;
    };
  }, [pendingIds, genVideo]);

  const isFirst = parts.length === 0;

  const onGenerate = async () => {
    if (!input.trim()) return;
    const isNewStory = !story;
    setLoading(true);
    const userInput = input.trim();
    setInput("");
    try {
      const res = await generate({ data: { storyId: story?.id ?? null, userInput } });
      const newPart = res.part as Part;
      setParts((p) => [...p, newPart]);
      setStory((s) =>
        s
          ? { ...s, characters: res.characters }
          : {
              id: res.storyId,
              title: userInput.slice(0, 60),
              is_public: false,
              characters: res.characters,
            },
      );
      onAfterGenerate?.(res.storyId);
      // For new stories, navigation mounts the story page which auto-triggers pending video gen
      if (!isNewStory) {
        void startVideoGen(newPart.id);
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Something went wrong");
      setInput(userInput);
    } finally {
      setLoading(false);
    }
  };

  const onTogglePublic = async (val: boolean) => {
    if (!story) return;
    const prev = story.is_public;
    setStory({ ...story, is_public: val });
    try {
      await togglePublic({ data: { storyId: story.id, isPublic: val } });
      toast.success(val ? "Story is now public" : "Story is private");
    } catch (e) {
      setStory({ ...story, is_public: prev });
      toast.error(e instanceof Error ? e.message : "Failed to update");
    }
  };

  const onCopyShareLink = async () => {
    if (!story) return;
    const url = `${window.location.origin}${import.meta.env.BASE_URL.replace(/\/$/, "")}/share/${story.id}`;
    try {
      await navigator.clipboard.writeText(url);
      toast.success("Share link copied");
    } catch {
      toast.error("Could not copy share link");
    }
  };

  const onExport = () => {
    if (!story || parts.length === 0) return;
    const md =
      `# ${story.title}\n\n` +
      (story.characters?.length
        ? `**Characters:** ${story.characters.join(", ")}\n\n---\n\n`
        : "") +
      parts
        .map((p) => `## Chapter ${p.part_index}\n\n_Direction: ${p.user_input}_\n\n${p.ai_text}`)
        .join("\n\n");
    const blob = new Blob([md], { type: "text/markdown" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `${story.title.replace(/[^a-z0-9-_]+/gi, "_")}.md`;
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <div className="mx-auto max-w-3xl px-6 py-8">
      {story && (
        <header className="mb-6 rounded-xl border border-border/60 bg-card/60 p-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0">
              <h1 className="truncate font-display text-2xl text-gradient-gold">{story.title}</h1>
              <p className="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground">
                <Brain className="h-3 w-3" />
                {parts.length} part{parts.length !== 1 ? "s" : ""} remembered
              </p>
            </div>
            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                onClick={onExport}
                disabled={parts.length === 0}
                className="gap-2"
              >
                <Download className="h-3.5 w-3.5" /> Export
              </Button>
              <div className="flex items-center gap-2 rounded-md border border-border bg-secondary/40 px-3 py-1.5">
                <Switch checked={story.is_public} onCheckedChange={onTogglePublic} />
                <span className="text-xs">Public</span>
              </div>
              {story.is_public && (
                <Button variant="outline" size="sm" onClick={onCopyShareLink} className="gap-2">
                  <LinkIcon className="h-3.5 w-3.5" /> Copy link
                </Button>
              )}
            </div>
          </div>

          {story.characters && story.characters.length > 0 && (
            <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-border/50 pt-3">
              <Users className="h-3.5 w-3.5 text-primary/70" />
              {story.characters.map((c) => (
                <span
                  key={c}
                  className="rounded-full border border-primary/30 bg-primary/10 px-2.5 py-0.5 text-xs text-primary"
                >
                  {c}
                </span>
              ))}
            </div>
          )}
        </header>
      )}

      {isFirst && !story && (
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
        {parts.map((p) => {
          const vstatus = p.video_status ?? "pending";
          return (
            <article
              key={p.id}
              className="rounded-xl border border-border/60 bg-card/70 p-6 shadow-card backdrop-blur-sm"
            >
              <div className="mb-3 flex items-center gap-2 text-xs uppercase tracking-widest text-primary/80">
                <span className="font-display">Chapter {p.part_index}</span>
                <span className="text-muted-foreground/60">— {p.user_input}</span>
              </div>

              {/* 3D AI Video */}
              {vstatus === "ready" && p.video_url ? (
                <video
                  src={p.video_url}
                  controls
                  loop
                  playsInline
                  className="mb-4 w-full rounded-lg border border-primary/20 shadow-glow"
                />
              ) : vstatus === "processing" || vstatus === "pending" ? (
                <div className="mb-4 flex aspect-video w-full items-center justify-center gap-3 rounded-lg border border-primary/20 bg-secondary/30 text-sm text-muted-foreground">
                  <Film className="h-5 w-5 animate-pulse text-primary" />
                  <span>Rendering 3D scene… this can take 1–3 minutes</span>
                </div>
              ) : vstatus === "failed" ? (
                <div className="mb-4 flex items-center justify-between gap-3 rounded-lg border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive">
                  <span className="flex items-center gap-2">
                    <AlertTriangle className="h-4 w-4" /> 3D video failed
                    {p.video_error ? `: ${p.video_error}` : ""}
                  </span>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      triggeredRef.current.delete(p.id);
                      startVideoGen(p.id);
                    }}
                  >
                    Retry
                  </Button>
                </div>
              ) : null}

              <div className="whitespace-pre-wrap font-serif text-[1.05rem] leading-relaxed text-foreground/95">
                {p.ai_text}
              </div>
            </article>
          );
        })}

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
      </section>
    </div>
  );
}
