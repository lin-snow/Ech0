import { createFileRoute } from "@tanstack/react-router";
import { webhooksQuery } from "../../../features/adminWebhooks/api";
import { WebhooksPage } from "../../../pages/admin/WebhooksPage";

export const Route = createFileRoute("/_panel/admin/webhooks")({
  loader: ({ context }) => context.queryClient.ensureQueryData(webhooksQuery()),
  component: WebhooksPage,
});
