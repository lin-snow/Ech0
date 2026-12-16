import { createFileRoute, redirect } from "@tanstack/react-router";
import { useEffect } from "react";
import { z } from "zod";
import { rememberHomeSearch } from "../../app/panel-background";
import { sessionQuery } from "../../api/session";
import { HomePage } from "../../pages/HomePage";

const homeSearchSchema = z.object({
  tab: z.enum(["explore", "circle"]).catch("explore").default("explore"),
});

export const Route = createFileRoute("/_public/")({
  validateSearch: homeSearchSchema,
  // The timeline is the signed-in home. Visitors get the public Explore page.
  beforeLoad: async ({ context }) => {
    const session = await context.queryClient.ensureQueryData(sessionQuery);
    if (!session) throw redirect({ to: "/explore" });
  },
  component: HomeRoute,
});

function HomeRoute() {
  const search = Route.useSearch();
  const { tab } = search;

  // A panel route keeps the timeline on screen; it reads this snapshot rather
  // than carrying the home's search params into the panel's URL.
  useEffect(() => {
    rememberHomeSearch({ tab });
  }, [tab]);

  return <HomePage search={search} />;
}
