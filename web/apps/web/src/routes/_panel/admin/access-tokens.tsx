import { createFileRoute } from "@tanstack/react-router";
import { credentialsQuery } from "../../../features/adminCredentials/api";
import { AccessTokensPage } from "../../../pages/admin/AccessTokensPage";

export const Route = createFileRoute("/_panel/admin/access-tokens")({
  loader: ({ context }) => context.queryClient.ensureQueryData(credentialsQuery),
  component: AccessTokensPage,
});
