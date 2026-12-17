import { createFileRoute } from "@tanstack/react-router";
import { settingQuery } from "../../../features/settings/api";
import { NotificationsPage } from "../../../pages/admin/NotificationsPage";

export const Route = createFileRoute("/_panel/admin/notifications")({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(settingQuery("setting.mail")),
      context.queryClient.ensureQueryData(settingQuery("setting.notification")),
    ]),
  component: NotificationsPage,
});
