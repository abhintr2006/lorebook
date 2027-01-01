import { useEffect, useRef, useState } from "react";
import {
  generateStoryPart,
  getChapterVideoStatus,
  setStoryPublic,
  startChapterVideo,
} from "@/lib/api";
import { emptyStoryMemory, type Part, type StoryMeta } from "@/lib/story-memory";
import { MemorySheet } from "@/components/memory-sheet";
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

export type { Part, StoryMeta } from "@/lib/story-memory";

export function StoryWorkspace({
  initialStory,
  initialParts,
  initialIndexedCount = 0,
  onAfterGenerate,
}: {
  initialStory: StoryMeta | null;
  initialParts: Part[];
  initialIndexedCount?: number;
  onAfterGenerate?: (storyId: string) => void;
}) {
  const [story, setStory] = useState<StoryMeta | null>(initialStory);
  const [parts, setParts] = useState<Part[]>(initialParts);
  const [indexedCount, setIndexedCount] = useState<number>(initialIndexedCount);
  const [memoryOpen, setMemoryOpen] = useState(false);
  const [input, setInput] = useState("");
  const [loading, setLoading] = useState(false);
  const endRef = useRef<HTMLDivElement>(null);
  const triggeredRef = useRef<Set<string>>(new Set());
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [parts.length, loading]);

  const startVideoGen = async (partId: string, markProcessing = true) => {
    if (triggeredRef.current.has(partId)) return;
    triggeredRef.current.add(partId);
    if (markProcessing) {
      setParts((ps) =>
        ps.map((p) =>
          p.id === partId ? { ...p, video_status: "processing", video_error: null } : p,
        ),
      );
    }
    try {
      const res = await startChapterVideo(partId);
      if (!mountedRef.current) return;
      if (res.status === "ready" && res.videoUrl) {
        setParts((ps) =>
          ps.map((p) =>
            p.id === partId
              ? { ...p, video_url: res.videoUrl, video_status: "ready", video_error: null }
              : p,
          ),
        );
      } else {
        setParts((ps) =>
          ps.map((p) =>
            p.id === partId ? { ...p, video_status: "processing", video_error: null } : p,
          ),
        );
      }
    } catch (e) {
      if (!mountedRef.current) return;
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
    for (const partId of pendingIds.split(",")) {
      if (triggeredRef.current.has(partId)) continue;
      triggeredRef.current.add(partId);
      startChapterVideo(partId)
        .then((res) => {
          if (!mountedRef.current) return;
          if (res.status === "ready" && res.videoUrl) {
            setParts((ps) =>
              ps.map((p) =>
                p.id === partId
                  ? { ...p, video_url: res.videoUrl, video_status: "ready", video_error: null }
                  : p,
              ),
            );
          } else {
            setParts((ps) =>
              ps.map((p) =>
                p.id === partId ? { ...p, video_status: "processing", video_error: null } : p,
              ),
            );
          }
        })
        .catch((e) => {
          if (!mountedRef.current) return;
          const msg = e instanceof Error ? e.message : "Video generation failed";
          setParts((ps) =>
            ps.map((p) =>
              p.id === partId ? { ...p, video_status: "failed", video_error: msg } : p,
            ),
          );
          toast.error(`3D video failed: ${msg}`);
        });
    }
  }, [pendingIds]);

  // Poll backend every 4s for any chapter video currently processing
  const processingIds = parts
    .filter((p) => p.video_status === "processing")
    .map((p) => p.id)
    .join(",");

  useEffect(() => {
    if (!processingIds) return;
    let active = true;
    const ids = processingIds.split(",");
    const inFlight = new Set<string>();

    const poll = () => {
      for (const partId of ids) {
        if (inFlight.has(partId)) continue;
        inFlight.add(partId);
        getChapterVideoStatus(partId)
          .then((res) => {
            if (!active) return;
            if (res.videoStatus === "ready") {
              setParts((ps) =>
                ps.map((p) =>
                  p.id === partId
                    ? { ...p, video_status: "ready", video_url: res.videoUrl, video_error: null }
                    : p,
                ),
              );
            } else if (res.videoStatus === "failed") {
              const msg = res.videoError || "Video generation failed";
              setParts((ps) =>
                ps.map((p) =>
                  p.id === partId ? { ...p, video_status: "failed", video_error: msg } : p,
                ),
              );
            }
          })
          .catch(() => {
            // Keep polling on transient errors; next tick will retry.
          })
          .finally(() => {
            inFlight.delete(partId);
          });
      }
    };

    const timer = window.setInterval(poll, 4000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [processingIds]);

  const isFirst = parts.length === 0;

  const characterNames = (() => {
    const fromMemory = (story?.memory?.characters ?? []).map((c) => c.name.trim()).filter(Boolean);
    return fromMemory.length > 0 ? fromMemory : (story?.characters ?? []);
  })();

  const onGenerate = async () => {
    if (!input.trim()) return;
    const isNewStory = !story;
    setLoading(true);
    const userInput = input.trim();
    setInput("");
    try {
      const res = await generateStoryPart({ storyId: story?.id ?? null, userInput });
      const newPart = res.part;
      setParts((p) => [...p, newPart]);
      setIndexedCount(res.indexedCount);
      setStory((s) => ({
        id: s?.id ?? res.storyId,
        title: s?.title ?? userInput.slice(0, 60),
        is_public: s?.is_public ?? false,
        characters: res.characters,
        summary: res.summary,
        summaryThroughPart: res.summaryThroughPart,
        memory: res.memory,
      }));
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
    setStory((s) => (s ? { ...s, is_public: val } : s));
    try {
      await setStoryPublic(story.id, val);
      toast.success(val ? "Story is now public" : "Story is private");
    } catch (e) {
      setStory((s) => (s ? { ...s, is_public: prev } : s));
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
      (characterNames.length > 0 ? `**Characters:** ${characterNames.join(", ")}\n\n---\n\n` : "") +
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
                <span>
                  {parts.length} part{parts.length !== 1 ? "s" : ""} remembered
                  {(parts.length > 5 || indexedCount > 0) &&
                    ` · ${indexedCount} indexed for recall`}
                </span>
              </p>
            </div>
            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                onClick={() => setMemoryOpen(true)}
                className="gap-2"
              >
                <Brain className="h-3.5 w-3.5" /> Memory
              </Button>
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

          {characterNames.length > 0 && (
            <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-border/50 pt-3">
              <Users className="h-3.5 w-3.5 text-primary/70" />
              {characterNames.map((c) => (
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

      {story && (
        <MemorySheet
          open={memoryOpen}
          onOpenChange={setMemoryOpen}
          summary={story.summary}
          summaryThroughPart={story.summaryThroughPart}
          memory={story.memory ?? emptyStoryMemory()}
          indexedCount={indexedCount}
          totalParts={parts.length}
        />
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
              <div className="mb-3 flex flex-wrap items-center gap-2 text-xs uppercase tracking-widest text-primary/80">
                <span className="font-display">Chapter {p.part_index}</span>
                <span className="text-muted-foreground/60">— {p.user_input}</span>
                {p.recalled_parts && p.recalled_parts.length > 0 && (
                  <span className="ml-auto inline-flex items-center gap-1 rounded-full border border-border/60 bg-secondary/40 px-2 py-0.5 text-[11px] normal-case tracking-normal text-muted-foreground">
                    <Brain className="h-3 w-3 text-primary/70" />
                    Recalled {p.recalled_parts.map((n) => `Ch. ${n}`).join(", ")}
                  </span>
                )}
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
                      void startVideoGen(p.id);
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
