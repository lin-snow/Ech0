import { createFileRoute, redirect } from "@tanstack/react-router";

/**
 * The peer stream is now the Circle tab of the home surface. The old path
 * stays a redirect so existing links land on the same feed.
 */
export const Route = createFileRoute("/_session/hub")({
  beforeLoad: () => {
    throw redirect({ to: "/", search: { tab: "circle" } });
  },
});
