import { createFileRoute } from "@tanstack/react-router";
import { settingQuery } from "../../../features/settings/api";
import { GeneralPage } from "../../../pages/admin/GeneralPage";

export const Route = createFileRoute("/_panel/admin/general")({
  loader: ({ context }) => context.queryClient.ensureQueryData(settingQuery("setting.system")),
  component: GeneralPage,
});
