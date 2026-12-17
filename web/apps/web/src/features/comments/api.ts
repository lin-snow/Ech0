import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { Comment } from "@ech0/api-client";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { invalidateEcho } from "@/entities/echo";
import { toast } from "@/lib/toast";

const PAGE_SIZE = 100;
const MAX_PAGES = 100;

export interface CreateCommentInput {
  echoId: string;
  parentId?: string;
  authorName?: string;
  authorEmail?: string;
  authorWebsite?: string;
  content?: string;
  formToken?: string;
  honeypot?: string;
  captchaToken?: string;
}

export const commentKeys = {
  all: ["comments"] as const,
  thread: (echoId: string) => [...commentKeys.all, "thread", echoId] as const,
  form: (echoId: string) => [...commentKeys.all, "form", echoId] as const,
};

async function fetchEchoComments(echoId: string): Promise<Comment[]> {
  const comments: Comment[] = [];
  const seenTokens = new Set<string>();
  let pageToken: string | undefined;

  for (let page = 0; page < MAX_PAGES; page += 1) {
    const response = await api.comments.listForEcho(echoId, {
      pageSize: PAGE_SIZE,
      ...(pageToken ? { pageToken } : {}),
    });
    comments.push(...(response.items ?? []));

    const nextToken = response.nextPageToken || "";
    if (!nextToken || seenTokens.has(nextToken)) break;
    seenTokens.add(nextToken);
    pageToken = nextToken;
  }

  return comments;
}

/**
 * A public Echo returns its whole thread: roots, replies, and tombstone
 * ancestors needed to keep the two-level nesting intact.
 */
export function commentThreadQuery(echoId: string) {
  return queryOptions({
    queryKey: commentKeys.thread(echoId),
    queryFn: () => fetchEchoComments(echoId),
    staleTime: 0,
  });
}

/**
 * The form token and captcha policy are per-open. `gcTime: 0` guarantees every
 * dialog opening issues a fresh form instead of reusing a stale token.
 */
export function commentFormQuery(echoId: string) {
  return queryOptions({
    queryKey: commentKeys.form(echoId),
    queryFn: () => api.comments.getForm(echoId),
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
  });
}

export function useCreateComment() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (input: CreateCommentInput) => api.comments.create(input),
    onSuccess: (_comment, input) => {
      void queryClient.invalidateQueries({ queryKey: commentKeys.thread(input.echoId) });
      invalidateEcho(queryClient, input.echoId);
    },
  });
}

export function useDeleteComment(echoId: string) {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (id: string) => api.comments.remove(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: commentKeys.thread(echoId) });
      invalidateEcho(queryClient, echoId);
      toast.success(t("comments.toast.deleted"));
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}
