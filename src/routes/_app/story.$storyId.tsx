import { createFileRoute, getRouteApi, notFound } from "@tanstack/react-router";
import { getStory } from "@/server/story.functions";
import { StoryWorkspace, type Part, type StoryMeta } from "@/components/story-workspace";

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
      { title: `${loaderData?.story?.title ?? "Story"} — Mnemos` },
      { name: "description", content: "Continue your AI-generated story." },
    ],
  }),
  component: StoryPage,
  errorComponent: ({ error }) => (
    <div className="p-10 text-center text-muted-foreground">
      Could not load story: {error.message}
    </div>
  ),
  notFoundComponent: () => (
    <div className="p-10 text-center text-muted-foreground">Story not found.</div>
  ),
});

const layoutApi = getRouteApi("/_app");

function StoryPage() {
  const { story, parts } = Route.useLoaderData();
  const ctx = layoutApi.useRouteContext() as any;
  return (
    <StoryWorkspace
      initialStory={story as StoryMeta}
      initialParts={parts as Part[]}
      onAfterGenerate={() => ctx.refreshLibrary?.()}
    />
  );
}
