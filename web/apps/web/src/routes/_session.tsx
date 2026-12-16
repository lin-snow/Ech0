import { Outlet, createFileRoute } from "@tanstack/react-router";
import { requireSession } from "../app/access";
import { HomeShell } from "../app/layouts/HomeShell";

/** The signed-in reading surface: articles, the circle, and the assistant. */
export const Route = createFileRoute("/_session")({
  beforeLoad: async ({ context, location }) => {
    await requireSession(context, location.href);
  },
  component: RouteComponent,
});

function RouteComponent() {
  return (
    <HomeShell>
      <Outlet />
    </HomeShell>
  );
}
