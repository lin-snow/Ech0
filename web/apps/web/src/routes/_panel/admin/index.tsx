import { createFileRoute, redirect } from "@tanstack/react-router";

/** `/admin` has no overview endpoint; General is the canonical landing tab. */
export const Route = createFileRoute("/_panel/admin/")({
  beforeLoad: () => {
    throw redirect({ to: "/admin/general" });
  },
});
