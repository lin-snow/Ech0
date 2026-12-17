import { Outlet, createFileRoute } from "@tanstack/react-router";
import { requireSession } from "../app/access";

/**
 * Session gate for the management surfaces. Each section supplies its own
 * PanelShell so the navigation belongs to the section, not to the URL prefix.
 */
export const Route = createFileRoute("/_panel")({
  beforeLoad: async ({ context, location }) => {
    await requireSession(context, location.href);
  },
  component: Outlet,
});
