import { createFileRoute, redirect } from "@tanstack/react-router";
import { getSettings, updateSettings } from "@/api";
import { CURRENT_ONBOARDING_VERSION, homeChatId } from "@/lib/onboarding";

export const Route = createFileRoute("/")({
  beforeLoad: async ({ context }) => {
    const settingsData = await context.queryClient.fetchQuery({
      queryKey: ["settings"],
      queryFn: getSettings,
      staleTime: 0,
    });
    // Spark AI: no sign-in welcome screens; mark setup as done and go to the chat
    if (settingsData.settings.OnboardingVersion < CURRENT_ONBOARDING_VERSION) {
      void updateSettings({ ...settingsData.settings, OnboardingVersion: CURRENT_ONBOARDING_VERSION }).catch(() => {});
    }

    const chatId = homeChatId();

    throw redirect({
      to: "/c/$chatId",
      params: { chatId },
      mask: {
        to: "/",
      },
    });
  },
});
