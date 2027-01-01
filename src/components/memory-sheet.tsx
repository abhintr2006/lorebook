import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import type { StoryMemory } from "@/lib/story-memory";
import { Brain, Compass, GitBranch, ScrollText, Users } from "lucide-react";

export function MemorySheet({
  open,
  onOpenChange,
  summary,
  summaryThroughPart,
  memory,
  indexedCount,
  totalParts,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  summary: string;
  summaryThroughPart: number;
  memory: StoryMemory;
  indexedCount: number;
  totalParts: number;
}) {
  const characters = memory.characters ?? [];
  const locations = memory.locations ?? [];
  const threads = (memory.threads ?? []).filter((t) => t.trim() !== "");

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="right"
        className="flex w-full flex-col gap-0 border-l border-border/60 bg-card/95 p-0 backdrop-blur-md sm:max-w-md"
      >
        <SheetHeader className="border-b border-border/60 px-6 py-5 text-left">
          <SheetTitle className="flex items-center gap-2 font-display text-xl text-gradient-gold">
            <Brain className="h-5 w-5 text-primary" />
            Story Memory
          </SheetTitle>
          <SheetDescription className="text-xs text-muted-foreground">
            Read-only continuity ledger tracked automatically across chapters.
          </SheetDescription>
        </SheetHeader>

        <div className="flex-1 space-y-6 overflow-y-auto px-6 py-5">
          {/* Recap */}
          <section className="space-y-2.5">
            <div className="flex items-center justify-between gap-2">
              <h3 className="flex items-center gap-2 font-display text-sm uppercase tracking-wider text-primary/90">
                <ScrollText className="h-4 w-4 text-primary/80" />
                Recap
              </h3>
              {summaryThroughPart > 0 && (
                <span className="rounded-full border border-primary/25 bg-primary/10 px-2 py-0.5 text-[11px] text-primary">
                  Through chapter {summaryThroughPart}
                </span>
              )}
            </div>
            {summaryThroughPart > 0 && summary.trim() !== "" ? (
              <div className="whitespace-pre-wrap rounded-xl border border-border/60 bg-card/70 p-4 font-serif text-sm leading-relaxed text-foreground/90">
                {summary}
              </div>
            ) : (
              <p className="rounded-xl border border-border/50 bg-secondary/20 p-4 text-xs leading-relaxed text-muted-foreground">
                Appears automatically once the story grows past 5 chapters — recent chapters are
                remembered word-for-word.
              </p>
            )}
          </section>

          {/* Characters */}
          <section className="space-y-2.5">
            <h3 className="flex items-center gap-2 font-display text-sm uppercase tracking-wider text-primary/90">
              <Users className="h-4 w-4 text-primary/80" />
              Characters
            </h3>
            {characters.length > 0 ? (
              <div className="space-y-2.5">
                {characters.map((c, idx) => (
                  <div
                    key={`${c.name}-${idx}`}
                    className="rounded-xl border border-border/60 bg-card/70 p-3.5"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="font-medium text-primary">{c.name}</span>
                      {c.role.trim() !== "" && (
                        <span className="rounded-full border border-primary/25 bg-primary/10 px-2 py-0.5 text-[11px] text-primary/90">
                          {c.role}
                        </span>
                      )}
                    </div>
                    {c.appearance.trim() !== "" && (
                      <p className="mt-1.5 text-xs leading-relaxed text-foreground/85">
                        {c.appearance}
                      </p>
                    )}
                    {c.status.trim() !== "" && (
                      <p className="mt-1.5 text-xs text-muted-foreground">
                        <span className="font-medium text-foreground/75">Status:</span> {c.status}
                      </p>
                    )}
                  </div>
                ))}
              </div>
            ) : (
              <p className="rounded-xl border border-border/50 bg-secondary/20 p-3.5 text-xs text-muted-foreground">
                No characters recorded yet.
              </p>
            )}
          </section>

          {/* Places & Rules */}
          <section className="space-y-2.5">
            <h3 className="flex items-center gap-2 font-display text-sm uppercase tracking-wider text-primary/90">
              <Compass className="h-4 w-4 text-primary/80" />
              Places &amp; Rules
            </h3>
            {locations.length > 0 ? (
              <div className="space-y-2.5">
                {locations.map((loc, idx) => (
                  <div
                    key={`${loc.name}-${idx}`}
                    className="rounded-xl border border-border/60 bg-card/70 p-3.5"
                  >
                    <p className="font-medium text-primary">{loc.name}</p>
                    {loc.description.trim() !== "" && (
                      <p className="mt-1 text-xs leading-relaxed text-foreground/85">
                        {loc.description}
                      </p>
                    )}
                  </div>
                ))}
              </div>
            ) : (
              <p className="rounded-xl border border-border/50 bg-secondary/20 p-3.5 text-xs text-muted-foreground">
                No places or rules recorded yet.
              </p>
            )}
          </section>

          {/* Open Threads */}
          <section className="space-y-2.5">
            <h3 className="flex items-center gap-2 font-display text-sm uppercase tracking-wider text-primary/90">
              <GitBranch className="h-4 w-4 text-primary/80" />
              Open Threads
            </h3>
            {threads.length > 0 ? (
              <ul className="list-disc space-y-2 rounded-xl border border-border/60 bg-card/70 py-3.5 pl-8 pr-4 text-sm text-foreground/90">
                {threads.map((thread, idx) => (
                  <li key={`${thread}-${idx}`} className="leading-relaxed">
                    {thread}
                  </li>
                ))}
              </ul>
            ) : (
              <p className="rounded-xl border border-border/50 bg-secondary/20 p-3.5 text-xs text-muted-foreground">
                No open threads tracked yet.
              </p>
            )}
          </section>
        </div>

        <footer className="border-t border-border/60 bg-background/40 px-6 py-4">
          <p className="flex items-center gap-2 text-xs text-muted-foreground">
            <Brain className="h-3.5 w-3.5 text-primary/70" />
            <span>
              {indexedCount} of {totalParts} chapters indexed for semantic recall
            </span>
          </p>
        </footer>
      </SheetContent>
    </Sheet>
  );
}
