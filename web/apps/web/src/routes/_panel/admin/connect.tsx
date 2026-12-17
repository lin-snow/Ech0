import { createFileRoute } from "@tanstack/react-router";
import { connectPeersQuery, connectProfileQuery } from "../../../features/adminConnect/api";
import { ConnectPage } from "../../../pages/admin/ConnectPage";

export const Route = createFileRoute("/_panel/admin/connect")({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(connectProfileQuery),
      context.queryClient.ensureQueryData(connectPeersQuery),
    ]),
  component: ConnectPage,
});
