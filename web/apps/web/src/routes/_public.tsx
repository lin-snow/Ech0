import { Outlet, createFileRoute } from "@tanstack/react-router";
import { HomeShell } from "../app/layouts/HomeShell";

export const Route = createFileRoute("/_public")({
  component: RouteComponent,
});

function RouteComponent() {
  return (
    <HomeShell>
      <Outlet />
    </HomeShell>
  );
}
