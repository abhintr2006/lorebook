import { createFileRoute, Link, notFound } from "@tanstack/react-router";
import { getPublicStory } from "@/lib/story.functions";
import { BookOpen, Users } from "lucide-react";

export const Route = createFileRoute("/share/$storyId")({
  loader: async ({ params }) => {
    const res = await getPublicStory({ data: { storyId: params.storyId } });
    if (!res.story) throw notFound();
    return res;
  },
  head: ({ loaderData }) => ({
    meta: [
      { title: `${loaderData?.story?.title ?? "Shared Story"} — Lorebook` },
      { name: "description", content: "A story crafted with AI memory on Lorebook." },
      { property: "og:title", content: `${loaderData?.story?.title ?? "Shared Story"} — Lorebook` },
      { property: "og:description", content: "A story crafted with AI memory on Lorebook." },
    ],
  }),
  component: SharePage,
  notFoundComponent: () => (
    <div className="flex min-h-screen items-center justify-center p-10 text-center text-muted-foreground">
      This story is private or doesn't exist.
    </div>
  ),
});

function SharePage() {
  const { story, parts } = Route.useLoaderData();
  if (!story) return null;

  return (
    <div className="min-h-screen">
      <header className="border-b border-border/50 backdrop-blur-sm">
        <div className="mx-auto flex max-w-3xl items-center justify-between px-6 py-4">
          <Link to="/" className="flex items-center gap-2">
            <div className="flex h-8 w-8 items-center justify-center rounded-md bg-primary/10 ring-1 ring-primary/30">
              <BookOpen className="h-4 w-4 text-primary" />
            </div>
            <span className="font-display text-lg text-gradient-gold">Lorebook</span>
          </Link>
          <Link to="/" className="text-xs text-muted-foreground hover:text-primary">
            Write your own →
          </Link>
        </div>
      </header>

      <main className="mx-auto max-w-3xl px-6 py-10">
        <h1 className="font-display text-4xl text-gradient-gold">{story.title}</h1>
        {Array.isArray(story.characters) && (story.characters as string[]).length > 0 && (
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <Users className="h-4 w-4 text-primary/70" />
            {(story.characters as string[]).map((c: string) => (
              <span
                key={c}
                className="rounded-full border border-primary/30 bg-primary/10 px-2.5 py-0.5 text-xs text-primary"
              >
                {c}
              </span>
            ))}
          </div>
        )}

        <div className="mt-8 space-y-6">
          {parts.map((p) => (
            <article
              key={p.id}
              className="rounded-xl border border-border/60 bg-card/70 p-6 shadow-card backdrop-blur-sm"
            >
              <div className="mb-3 text-xs uppercase tracking-widest text-primary/80">
                <span className="font-display">Chapter {p.part_index}</span>
              </div>
              {p.video_url && p.video_status === "ready" && (
                <video
                  src={p.video_url}
                  controls
                  loop
                  playsInline
                  className="mb-4 w-full rounded-lg border border-primary/20 shadow-glow"
                />
              )}
              <div className="whitespace-pre-wrap font-serif text-[1.05rem] leading-relaxed text-foreground/95">
                {p.ai_text}
              </div>
            </article>
          ))}
        </div>

        <footer className="mt-16 border-t border-border/40 pt-6 text-center text-xs text-muted-foreground">
          A tale woven on{" "}
          <Link to="/" className="text-primary hover:underline">
            Lorebook
          </Link>{" "}
          — AI storytelling with memory.
        </footer>
      </main>
    </div>
  );
}
