import {
  infiniteQueryOptions,
  queryOptions,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { Comment, CommentStatus } from "@ech0/api-client";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { toast } from "@/lib/toast";

const PAGE_SIZE = 20;

export interface AdminCommentFilters {
  status?: CommentStatus;
  echoId?: string;
  search?: string;
  pinned?: boolean;
}

export interface AdminCommentPage {
  items: Comment[];
  nextPageToken: string;
}

/**
 * The admin queue is one cursor stream per filter set. A mutation invalidates
 * the whole stream so every revision, status and pin state comes from the
 * server rather than a guessed local copy.
 */
export const adminCommentKeys = {
  all: ["admin-comments"] as const,
  list: (filters: AdminCommentFilters) => [...adminCommentKeys.all, "list", filters] as const,
};

export function adminCommentListQuery(filters: AdminCommentFilters) {
  return infiniteQueryOptions({
    queryKey: adminCommentKeys.list(filters),
    queryFn: async ({ pageParam }): Promise<AdminCommentPage> => {
      const page = await api.comments.listAdmin({
        ...filters,
        pageSize: PAGE_SIZE,
        pageToken: pageParam || undefined,
      });
      return { items: page.items, nextPageToken: page.nextPageToken };
    },
    initialPageParam: "",
    getNextPageParam: (lastPage: AdminCommentPage) => lastPage.nextPageToken || undefined,
  });
}

/**
 * The newest echoes, used to label the article filter and each row's article.
 * Its own key namespace: moderating a comment never refetches the index.
 */
export const commentEchoIndexQuery = queryOptions({
  queryKey: ["admin-comment-echoes"] as const,
  queryFn: async () => (await api.echoes.list({ pageSize: 100 })).items,
  staleTime: 60_000,
});

type ModerationStatus = "approved" | "rejected";
export type ModerationAction = "approve" | "reject" | "delete";

const STATUS_TOAST: Record<
  ModerationStatus,
  "admin.comments.toast.approved" | "admin.comments.toast.rejected"
> = {
  approved: "admin.comments.toast.approved",
  rejected: "admin.comments.toast.rejected",
};

const ACTION_TOAST: Record<
  ModerationAction,
  "admin.comments.toast.approved" | "admin.comments.toast.rejected" | "admin.comments.toast.deleted"
> = {
  approve: "admin.comments.toast.approved",
  reject: "admin.comments.toast.rejected",
  delete: "admin.comments.toast.deleted",
};

export interface SetCommentStatusInput {
  id: string;
  status: ModerationStatus;
  /** The version the moderator saw; the server rejects a stale write. */
  version?: string;
}

export function useSetCommentStatus() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ id, status, version }: SetCommentStatusInput) =>
      api.comments.updateStatus(id, status, version),
    onSuccess: (_comment, input) => {
      void queryClient.invalidateQueries({ queryKey: adminCommentKeys.all });
      toast.success(t(STATUS_TOAST[input.status]));
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}

export interface SetCommentPinnedInput {
  id: string;
  pinned: boolean;
  version?: string;
}

export function useSetCommentPinned() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ id, pinned, version }: SetCommentPinnedInput) =>
      api.comments.updatePinned(id, pinned, version),
    onSuccess: (_comment, input) => {
      void queryClient.invalidateQueries({ queryKey: adminCommentKeys.all });
      toast.success(
        t(input.pinned ? "admin.comments.toast.pinned" : "admin.comments.toast.unpinned"),
      );
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}

export interface ModerateCommentsInput {
  action: ModerationAction;
  ids: string[];
}

export function useModerateComments() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ action, ids }: ModerateCommentsInput) => api.comments.batchUpdate(action, ids),
    onSuccess: (_response, input) => {
      void queryClient.invalidateQueries({ queryKey: adminCommentKeys.all });
      toast.success(t(ACTION_TOAST[input.action]));
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}

export function useRemoveComment() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (id: string) => api.comments.remove(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminCommentKeys.all });
      toast.success(t("admin.comments.toast.deleted"));
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}
