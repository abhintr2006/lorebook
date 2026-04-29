import { createFileRoute, useRouter, getRouteApi } from "@tanstack/react-router";
import { StoryWorkspace } from "@/components/story-workspace";

export const Route = createFileRoute("/_app/")({
  component: NewStory,
  head: () => ({
    meta: [
      { title: "New Story — Mnemos" },
      { name: "description", content: "Begin a fresh tale. The AI remembers every chapter you write." },
    ],
  }),
});

const layoutApi = getRouteApi("/_app");

function NewStory() {
  const router = useRouter();
  const ctx = layoutApi.useRouteContext() as any;
  return (
    <StoryWorkspace
      initialStory={null}
      initialParts={[]}
      onAfterGenerate={(storyId) => {
        ctx.refreshLibrary?.();
        router.navigate({ to: "/story/$storyId", params: { storyId } });
      }}
    />
  );
}
