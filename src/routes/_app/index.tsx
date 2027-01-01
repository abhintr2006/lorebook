import { createFileRoute, useRouter } from "@tanstack/react-router";
import { StoryWorkspace } from "@/components/story-workspace";
import { refreshLibrary } from "@/routes/_app";

export const Route = createFileRoute("/_app/")({
  component: NewStory,
  head: () => ({
    meta: [
      { title: "New Story — Lorebook" },
      {
        name: "description",
        content: "Begin a fresh tale. The AI remembers every chapter you write.",
      },
    ],
  }),
});

function NewStory() {
  const router = useRouter();
  return (
    <StoryWorkspace
      initialStory={null}
      initialParts={[]}
      onAfterGenerate={(storyId) => {
        refreshLibrary();
        router.navigate({ to: "/story/$storyId", params: { storyId } });
      }}
    />
  );
}
