import { createFileRoute } from "@tanstack/react-router";
import {
  s3SettingQuery,
  storageMountsQuery,
  storageSettingQuery,
} from "../../../features/adminStorage/api";
import { StoragePage } from "../../../pages/admin/StoragePage";

export const Route = createFileRoute("/_panel/admin/storage")({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(s3SettingQuery),
      context.queryClient.ensureQueryData(storageSettingQuery),
      context.queryClient.ensureQueryData(storageMountsQuery),
    ]),
  component: StoragePage,
});
