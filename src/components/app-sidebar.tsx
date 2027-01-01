import { Link, useRouterState, useNavigate } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { useServerFn } from "@tanstack/react-start";
import { listStories, deleteStory } from "@/lib/story.functions";
import { supabase } from "@/integrations/supabase/client";
import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarHeader,
  SidebarFooter,
  useSidebar,
} from "@/components/ui/sidebar";
import { Button } from "@/components/ui/button";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { BookOpen, Plus, LogOut, Trash2, Globe } from "lucide-react";
import { toast } from "sonner";

type StoryRow = {
  id: string;
  title: string;
  updated_at: string;
  is_public: boolean;
  characters: string[] | null;
};

export function AppSidebar({ refreshKey = 0 }: { refreshKey?: number }) {
  const list = useServerFn(listStories);
  const del = useServerFn(deleteStory);
  const { state } = useSidebar();
  const collapsed = state === "collapsed";
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const [stories, setStories] = useState<StoryRow[]>([]);

  useEffect(() => {
    let active = true;
    list()
      .then((res) => {
        if (active) setStories(res.stories as StoryRow[]);
      })
      .catch((e) => {
        if (active) {
          toast.error(e instanceof Error ? e.message : "Failed to load stories");
        }
      });
    return () => {
      active = false;
    };
  }, [list, refreshKey]);

  const onLogout = async () => {
    await supabase.auth.signOut();
    navigate({ to: "/auth" });
  };

  const onDelete = async (id: string) => {
    try {
      await del({ data: { storyId: id } });
      setStories((s) => s.filter((x) => x.id !== id));
      toast.success("Story deleted");
      if (pathname === `/story/${id}`) navigate({ to: "/" });
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Failed to delete");
    }
  };

  return (
    <Sidebar collapsible="icon">
      <SidebarHeader className="border-b border-border/50">
        <Link to="/" className="flex items-center gap-2 px-2 py-2">
          <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-primary/10 ring-1 ring-primary/30">
            <BookOpen className="h-4 w-4 text-primary" />
          </div>
          {!collapsed && (
            <span className="font-display text-base text-gradient-gold">Lorebook</span>
          )}
        </Link>
      </SidebarHeader>

      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton asChild isActive={pathname === "/"}>
                  <Link to="/" className="gap-2">
                    <Plus className="h-4 w-4" />
                    {!collapsed && <span>New Story</span>}
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>

        <SidebarGroup>
          {!collapsed && <SidebarGroupLabel>Library</SidebarGroupLabel>}
          <SidebarGroupContent>
            <SidebarMenu>
              {stories.length === 0 && !collapsed && (
                <p className="px-2 py-1 text-xs text-muted-foreground/70">No stories yet.</p>
              )}
              {stories.map((s) => {
                const active = pathname === `/story/${s.id}`;
                return (
                  <SidebarMenuItem key={s.id} className="group">
                    <SidebarMenuButton asChild isActive={active}>
                      <Link
                        to="/story/$storyId"
                        params={{ storyId: s.id }}
                        className="flex items-center gap-2"
                      >
                        <BookOpen className="h-3.5 w-3.5 shrink-0 text-primary/70" />
                        {!collapsed && <span className="flex-1 truncate text-sm">{s.title}</span>}
                        {!collapsed && s.is_public && <Globe className="h-3 w-3 text-primary/60" />}
                      </Link>
                    </SidebarMenuButton>
                    {!collapsed && (
                      <AlertDialog>
                        <AlertDialogTrigger asChild>
                          <button
                            aria-label="Delete story"
                            className="absolute right-1 top-1.5 rounded p-1 opacity-0 transition hover:bg-destructive/20 hover:text-destructive group-hover:opacity-100"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </AlertDialogTrigger>
                        <AlertDialogContent>
                          <AlertDialogHeader>
                            <AlertDialogTitle>Delete this story?</AlertDialogTitle>
                            <AlertDialogDescription>
                              "{s.title}" and all its chapters will be permanently removed.
                            </AlertDialogDescription>
                          </AlertDialogHeader>
                          <AlertDialogFooter>
                            <AlertDialogCancel>Cancel</AlertDialogCancel>
                            <AlertDialogAction onClick={() => onDelete(s.id)}>
                              Delete
                            </AlertDialogAction>
                          </AlertDialogFooter>
                        </AlertDialogContent>
                      </AlertDialog>
                    )}
                  </SidebarMenuItem>
                );
              })}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>

      <SidebarFooter className="border-t border-border/50">
        <Button variant="ghost" onClick={onLogout} className="justify-start gap-2">
          <LogOut className="h-4 w-4" />
          {!collapsed && <span>Sign out</span>}
        </Button>
      </SidebarFooter>
    </Sidebar>
  );
}
