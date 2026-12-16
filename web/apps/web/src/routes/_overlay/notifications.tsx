import { createFileRoute } from "@tanstack/react-router";
import { NotificationInbox } from "../../features/notifications/ui/NotificationInbox";

export const Route = createFileRoute("/_overlay/notifications")({
  component: NotificationInbox,
});
