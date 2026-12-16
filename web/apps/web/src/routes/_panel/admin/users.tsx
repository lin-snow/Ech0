import { createFileRoute } from "@tanstack/react-router";
import { adminUsersQuery } from "../../../features/adminUsers/api";
import { UsersPage } from "../../../pages/admin/UsersPage";

export const Route = createFileRoute("/_panel/admin/users")({
  loader: ({ context }) => context.queryClient.ensureInfiniteQueryData(adminUsersQuery),
  component: UsersPage,
});
