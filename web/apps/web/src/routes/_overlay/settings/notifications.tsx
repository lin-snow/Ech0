import { createFileRoute } from "@tanstack/react-router";
import { NotificationPreferences } from "../../../features/notifications/ui/NotificationPreferences";

export const Route = createFileRoute("/_overlay/settings/notifications")({
  component: NotificationPreferences,
});
