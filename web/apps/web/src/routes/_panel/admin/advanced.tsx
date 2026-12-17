import { createFileRoute } from "@tanstack/react-router";
import { backupSettingQuery, egressSettingQuery } from "../../../features/adminStorage/api";
import { AdvancedPage } from "../../../pages/admin/AdvancedPage";

export const Route = createFileRoute("/_panel/admin/advanced")({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(egressSettingQuery),
      context.queryClient.ensureQueryData(backupSettingQuery),
    ]),
  component: AdvancedPage,
});
