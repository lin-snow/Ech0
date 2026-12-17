import { Outlet, createRootRouteWithContext } from "@tanstack/react-router";
import { bootstrap } from "@/app/access";
import type { RouterContext } from "@/app/router-context";
import { NotFound } from "@/components/ui/NotFound";
import { RouteError } from "@/components/ui/RouteError";

export const Route = createRootRouteWithContext<RouterContext>()({
  // Runs before every route: instance state first, then public settings and
  // session. `/setup` is the only screen allowed while uninitialized.
  beforeLoad: ({ context, location }) => bootstrap(context, location.pathname),
  component: Outlet,
  errorComponent: RouteError,
  notFoundComponent: NotFound,
});
