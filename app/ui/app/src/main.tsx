import { StrictMode } from "react";
import ReactDOM from "react-dom/client";
import { RouterProvider, createRouter } from "@tanstack/react-router";
import { QueryClientProvider } from "@tanstack/react-query";
import { routeTree } from "./routeTree.gen";
import { queryClient } from "./lib/queryClient";
import { userQueryOptions } from "./hooks/useUser";
import { StreamingProvider } from "./contexts/StreamingContext";
import { getModels } from "./api";

void queryClient.prefetchQuery(userQueryOptions);

const router = createRouter({
  routeTree,
  context: { queryClient },
});

// Register the router instance for type safety
declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

// Spark AI: hide the loading screen once the chat is ready (and it's been seen for a moment),
// with the spark flying up into the chat
const splashStart = performance.now();
async function hideSplash() {
  const el = document.getElementById("spark-splash");
  if (!el) return;
  try {
    await router.load();
    await queryClient.fetchQuery({ queryKey: ["models", ""], queryFn: () => getModels(""), staleTime: 5000 }).catch(() => {});
  } catch {
    /* show the app anyway */
  }
  const wait = Math.max(0, 1600 - (performance.now() - splashStart));
  setTimeout(() => {
    el.classList.add("leaving");
    setTimeout(() => el.remove(), 900);
  }, wait);
}

const rootElement = document.getElementById("root")!;
if (!rootElement.innerHTML) {
  const root = ReactDOM.createRoot(rootElement);
  root.render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <StreamingProvider>
          <RouterProvider router={router} />
        </StreamingProvider>
      </QueryClientProvider>
    </StrictMode>,
  );
}
void hideSplash();
