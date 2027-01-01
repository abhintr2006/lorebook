import { createFileRoute, Outlet, redirect, useRouter } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { useAuth } from "@/hooks/use-auth";
import { supabase } from "@/integrations/supabase/client";
import { AppSidebar } from "@/components/app-sidebar";
import { SidebarProvider, SidebarTrigger, SidebarInset } from "@/components/ui/sidebar";
import { Loader2 } from "lucide-react";

export const Route = createFileRoute("/_app")({
  component: AppLayout,
  beforeLoad: async () => {
    const { data } = await supabase.auth.getSession();
    if (!data.session) throw redirect({ to: "/auth" });
  },
});

function AppLayout() {
  const { loading, user } = useAuth();
  const [refreshKey, setRefreshKey] = useState(0);
  const router = useRouter();

  useEffect(() => {
    const handler = () => setRefreshKey((k) => k + 1);
    window.addEventListener("lorebook:refresh-library", handler);
    return () => window.removeEventListener("lorebook:refresh-library", handler);
  }, []);

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <Loader2 className="h-6 w-6 animate-spin text-primary" />
      </div>
    );
  }
  if (!user) {
    router.navigate({ to: "/auth" });
    return null;
  }

  return (
    <SidebarProvider>
      <div className="flex min-h-screen w-full">
        <AppSidebar refreshKey={refreshKey} />
        <SidebarInset className="flex flex-1 flex-col">
          <header className="flex h-12 items-center gap-2 border-b border-border/40 px-3">
            <SidebarTrigger />
            <span className="text-xs text-muted-foreground">{user.email}</span>
          </header>
          <main className="flex-1">
            <Outlet />
          </main>
        </SidebarInset>
      </div>
    </SidebarProvider>
  );
}

export function refreshLibrary() {
  window.dispatchEvent(new Event("lorebook:refresh-library"));
}
