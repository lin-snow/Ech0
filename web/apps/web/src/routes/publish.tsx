import { createFileRoute, redirect } from "@tanstack/react-router";

/** `/publish` was a home tab; publishing now opens the composer dialog from the shell. */
export const Route = createFileRoute("/publish")({
  beforeLoad: () => {
    throw redirect({ to: "/" });
  },
});
