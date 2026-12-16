import { infiniteQueryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey, isSessionStale } from "@/api/errors";
import { sessionQuery } from "@/api/session";
import { toast } from "@/lib/toast";

const PAGE_SIZE = 20;

/** One cursor stream for the member list; every mutation refreshes it. */
export const adminUsersQuery = infiniteQueryOptions({
  queryKey: ["admin", "users"] as const,
  queryFn: ({ pageParam }) =>
    api.users.list({ pageSize: PAGE_SIZE, pageToken: pageParam || undefined }),
  initialPageParam: "",
  getNextPageParam: (last) => last.nextPageToken || undefined,
});

/**
 * Role and status changes can alter who may do what, so the session-carrying
 * identity is refreshed alongside the list.
 */
function useInvalidateUsers() {
  const queryClient = useQueryClient();

  return () => {
    void queryClient.invalidateQueries({ queryKey: adminUsersQuery.queryKey });
    void queryClient.invalidateQueries({ queryKey: sessionQuery.queryKey });
  };
}

export interface UserMutationTarget {
  id: string;
  name: string;
}

export interface UpdateUserRoleInput extends UserMutationTarget {
  role: "admin" | "member";
}

export function useUpdateUserRole() {
  const invalidate = useInvalidateUsers();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ id, role }: UpdateUserRoleInput) => api.users.updateRole(id, role),
    onSuccess: (_user, input) => {
      invalidate();
      toast.success(t("admin.users.toasts.roleUpdated", { name: input.name }));
    },
    onError: (error) => {
      if (isSessionStale(error)) return;
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}

export interface UpdateUserStatusInput extends UserMutationTarget {
  status: "active" | "disabled";
}

export function useUpdateUserStatus() {
  const invalidate = useInvalidateUsers();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ id, status }: UpdateUserStatusInput) => api.users.updateStatus(id, status),
    onSuccess: (_user, input) => {
      invalidate();
      toast.success(t("admin.users.toasts.statusUpdated", { name: input.name }));
    },
    onError: (error) => {
      if (isSessionStale(error)) return;
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}

export interface TransferOwnershipInput extends UserMutationTarget {
  version?: string;
}

export function useTransferOwnership() {
  const invalidate = useInvalidateUsers();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ id, version }: TransferOwnershipInput) =>
      api.users.transferOwnership(id, version),
    onSuccess: (_result, input) => {
      invalidate();
      toast.success(t("admin.users.toasts.transferred", { name: input.name }));
    },
    onError: (error) => {
      if (isSessionStale(error)) return;
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}

export interface PurgeUserInput extends UserMutationTarget {
  confirmUsername: string;
}

export function usePurgeUser() {
  const invalidate = useInvalidateUsers();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ id, confirmUsername }: PurgeUserInput) => api.users.purge(id, confirmUsername),
    onSuccess: (_result, input) => {
      invalidate();
      toast.success(t("admin.users.toasts.purged", { name: input.name }));
    },
    onError: (error) => {
      if (isSessionStale(error)) return;
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}
