import { createFileRoute } from "@tanstack/react-router";
import { ExplorePage } from "../../pages/ExplorePage";

/**
 * The public stream. It is the landing page for anonymous visitors, and for a
 * member it is the Explore destination in the member shell.
 */
export const Route = createFileRoute("/_public/explore")({
  component: ExplorePage,
});
