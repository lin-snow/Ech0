import { createFileRoute, redirect } from "@tanstack/react-router";

/** `/settings` has no separate overview; profile is the canonical landing tab. */
export const Route = createFileRoute("/_overlay/settings/")({
  beforeLoad: () => {
    throw redirect({ to: "/settings/profile" });
  },
});
