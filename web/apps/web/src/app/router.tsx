import { createRouter } from "@tanstack/react-router";
import { api } from "@/api/client";
import { RoutePending } from "@/components/ui/RoutePending";
import { routeTree } from "@/routeTree.gen";
import { isPanelPath, rememberPanelReturn } from "./panel-background";
import { queryClient } from "./providers/query";
import type { RouterContext } from "./router-context";

export const router = createRouter({
  routeTree,
  context: { queryClient, api } satisfies RouterContext,

  // Query owns freshness. Router's preload cache would otherwise hide stale
  // data for 30 seconds and bypass Query's invalidation.
  defaultPreloadStaleTime: 0,
  defaultPreload: "intent",
  scrollRestoration: true,
  defaultPendingComponent: RoutePending,
  defaultPendingMs: 150,
  defaultPendingMinMs: 300,
});

/**
 * A panel is a detour from the reading surface, not a new destination. Keep
 * the location the visitor left so the sheet's back control can return there.
 */
router.subscribe("onBeforeNavigate", ({ fromLocation, toLocation }) => {
  if (!fromLocation || !isPanelPath(toLocation.pathname)) return;
  if (isPanelPath(fromLocation.pathname)) return;
  rememberPanelReturn(fromLocation.href);
});

/**
 * A 401 on an ordinary request means the cookie expired mid-session. Drop the
 * private cache before sending the visitor to sign in, never after.
 */
api.setUnauthorizedHandler(() => {
  queryClient.clear();

  const href = router.state.location.href;
  if (new URL(href, window.location.origin).pathname === "/login") return;

  void router.navigate({ to: "/login", search: { redirect: href } });
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
