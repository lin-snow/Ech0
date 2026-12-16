import { createFileRoute } from "@tanstack/react-router";
import { settingQuery } from "../../../features/settings/api";
import { AuthenticationPage } from "../../../pages/admin/AuthenticationPage";

export const Route = createFileRoute("/_panel/admin/authentication")({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(settingQuery("setting.auth.oauth2")),
      context.queryClient.ensureQueryData(settingQuery("setting.auth.passkey")),
    ]),
  component: AuthenticationPage,
});
