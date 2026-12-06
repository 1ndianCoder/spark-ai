import { AppSidebar } from "@/components/AppSidebar";
import { ConnectAppsScreen } from "@/components/Onboarding";
import { SidebarLayout } from "@/components/layout/layout";
import { createFileRoute, redirect } from "@tanstack/react-router";

export const Route = createFileRoute("/connect")({
  component: ConnectRoute,
  // Spark AI: the Apps page is for Ollama's connected apps, so it just opens the chat
  beforeLoad: () => {
    throw redirect({ to: "/" });
  },
});

function ConnectRoute() {
  return (
    <SidebarLayout title="Apps" sidebar={<AppSidebar current="apps" />}>
      <ConnectAppsScreen />
    </SidebarLayout>
  );
}
