import { createFileRoute } from "@tanstack/react-router";
import { ExplorePage } from "@/pages/ExplorePage";

/**
 * The public landing page. `/` sends anonymous visitors here; signed-in
 * visitors may still open it, and the shell swaps the sign-in link for a
 * return-to-timeline link.
 */
export const Route = createFileRoute("/explore")({
  component: ExplorePage,
});
