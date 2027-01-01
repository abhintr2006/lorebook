import { useEffect, useState } from "react";
import { createFileRoute, type ErrorComponentProps } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import { getStory } from "@/lib/api";
import type { GetStoryResponse } from "@/lib/story-memory";
import { StoryWorkspace } from "@/components/story-workspace";
import { refreshLibrary } from "@/routes/_app";

export const Route = createFileRoute("/_app/story/$storyId")({
  head: () => ({
    meta: [
      { title: "Story — Lorebook" },
      { name: "description", content: "Continue your AI-generated story." },
    ],
  }),
  component: StoryPage,
  errorComponent: ({ error }: ErrorComponentProps) => (
    <div className="p-10 text-center text-muted-foreground">
      Could not load story: {error instanceof Error ? error.message : "Unknown error"}
    </div>
  ),
});

function StoryPage() {
  const { storyId } = Route.useParams();
  return <StoryLoader key={storyId} storyId={storyId} />;
}

function StoryLoader({ storyId }: { storyId: string }) {
  const [data, setData] = useState<GetStoryResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notFound, setNotFound] = useState(false);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    getStory(storyId)
      .then((res) => {
        if (!active) return;
        setData(res);
        document.title = `${res.story.title} — Lorebook`;
      })
      .catch((e) => {
        if (!active) return;
        const msg = e instanceof Error ? e.message : "Unknown error";
        if (/not found/i.test(msg)) {
          setNotFound(true);
        } else {
          setError(msg);
        }
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [storyId]);

  if (loading) {
    return (
      <div className="flex min-h-[50vh] items-center justify-center">
        <Loader2 className="h-6 w-6 animate-spin text-primary" />
      </div>
    );
  }

  if (notFound || (!error && !data)) {
    return <div className="p-10 text-center text-muted-foreground">Story not found.</div>;
  }

  if (error || !data) {
    return (
      <div className="p-10 text-center text-muted-foreground">
        Could not load story: {error ?? "Unknown error"}
      </div>
    );
  }

  return (
    <StoryWorkspace
      key={data.story.id}
      initialStory={data.story}
      initialParts={data.parts}
      initialIndexedCount={data.indexedCount}
      onAfterGenerate={() => refreshLibrary()}
    />
  );
}
