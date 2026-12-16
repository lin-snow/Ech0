import { createFileRoute } from "@tanstack/react-router";
import { settingQuery } from "../../../features/settings/api";
import { CommentsPage } from "../../../pages/admin/CommentsPage";

export const Route = createFileRoute("/_panel/admin/comments")({
  loader: ({ context }) => context.queryClient.ensureQueryData(settingQuery("setting.comment")),
  component: CommentsPage,
});
