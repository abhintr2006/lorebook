import { createFileRoute, notFound, type ErrorComponentProps } from "@tanstack/react-router";
import { getStory } from "@/lib/story.functions";
import { StoryWorkspace, type Part, type StoryMeta } from "@/components/story-workspace";
import { refreshLibrary } from "@/routes/_app";

export const Route = createFileRoute("/_app/story/$storyId")({
  loader: async ({ params }) => {
    try {
      const res = await getStory({ data: { storyId: params.storyId } });
      return res;
    } catch {
      throw notFound();
    }
  },
  head: ({ loaderData }) => ({
    meta: [
      { title: `${loaderData?.story?.title ?? "Story"} — Lorebook` },
      { name: "description", content: "Continue your AI-generated story." },
    ],
  }),
  component: StoryPage,
  errorComponent: ({ error }: ErrorComponentProps) => (
    <div className="p-10 text-center text-muted-foreground">
      Could not load story: {error instanceof Error ? error.message : "Unknown error"}
    </div>
  ),
  notFoundComponent: () => (
    <div className="p-10 text-center text-muted-foreground">Story not found.</div>
  ),
});

function StoryPage() {
  const { story, parts } = Route.useLoaderData();
  return (
    <StoryWorkspace
      key={(story as StoryMeta).id}
      initialStory={story as StoryMeta}
      initialParts={parts as Part[]}
      onAfterGenerate={() => refreshLibrary()}
    />
  );
}
