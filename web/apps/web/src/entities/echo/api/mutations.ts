import {
  useMutation,
  useQueryClient,
  type InfiniteData,
  type QueryClient,
} from "@tanstack/react-query";
import type {
  EchoDraft,
  EchoExtensionDraft,
  Layout,
  ReactionKey,
  Visibility,
} from "@ech0/api-client";
import { api } from "@/api/client";
import type { EchoReaction, EchoView } from "../model/types";
import { echoKeys } from "./keys";
import { presentEcho } from "./present";
import type { EchoPageView } from "./queries";

type EchoPageData = InfiniteData<EchoPageView>;

function isPageData(data: unknown): data is EchoPageData {
  return typeof data === "object" && data !== null && "pages" in data;
}

function isEchoView(data: unknown): data is EchoView {
  return typeof data === "object" && data !== null && "blocks" in data;
}

/** Apply one Echo update to whichever cache entries hold it. */
function patchEcho(data: unknown, id: string, update: (echo: EchoView) => EchoView): unknown {
  if (isPageData(data)) {
    return {
      ...data,
      pages: data.pages.map((page) => ({
        ...page,
        items: page.items.map((echo) => (echo.id === id ? update(echo) : echo)),
      })),
    };
  }

  if (isEchoView(data)) return data.id === id ? update(data) : data;
  return data;
}

function patchCachedEcho(
  queryClient: QueryClient,
  id: string,
  update: (echo: EchoView) => EchoView,
): void {
  queryClient.setQueriesData({ queryKey: echoKeys.all }, (data: unknown) =>
    patchEcho(data, id, update),
  );
}

function applyReaction(
  echo: EchoView,
  key: string,
  emoji: string,
  delta: number,
  reacted: boolean,
): EchoView {
  const existing = echo.reactions.find((reaction) => reaction.key === key);
  if (!existing) {
    return {
      ...echo,
      reactions: [...echo.reactions, { key, emoji, count: Math.max(delta, 0), reacted }],
    };
  }

  return {
    ...echo,
    reactions: echo.reactions.map((reaction) =>
      reaction.key === key
        ? {
            ...reaction,
            emoji: emoji || reaction.emoji,
            count: Math.max(reaction.count + delta, 0),
            reacted,
          }
        : reaction,
    ),
  };
}

export interface ReactionVariables {
  echoId: string;
  key: string;
  emoji: string;
  /** The state before this click: true means the user is removing it. */
  wasReacted: boolean;
}

/**
 * Reaction toggle with an optimistic patch. Counts touch only the cached Echo,
 * never the whole feed, and a failure restores the snapshot.
 */
export function useReactionMutation(options: { onError?: (error: unknown) => void } = {}) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ echoId, key, wasReacted }: ReactionVariables) =>
      wasReacted
        ? api.echoes.removeReaction(echoId, key as ReactionKey)
        : api.echoes.addReaction(echoId, key as ReactionKey),

    onMutate: async (variables) => {
      await queryClient.cancelQueries({ queryKey: echoKeys.all });
      const snapshots = queryClient.getQueriesData({ queryKey: echoKeys.all });

      patchCachedEcho(queryClient, variables.echoId, (echo) =>
        applyReaction(
          echo,
          variables.key,
          variables.emoji,
          variables.wasReacted ? -1 : 1,
          !variables.wasReacted,
        ),
      );

      return { snapshots };
    },

    onError: (error, _variables, context) => {
      for (const [key, data] of context?.snapshots ?? []) {
        queryClient.setQueryData(key, data);
      }
      options.onError?.(error);
    },

    onSuccess: (counts, variables) => {
      const reactions: EchoReaction[] = counts.map((count) => ({
        key: count.reaction ?? "",
        emoji: count.emoji ?? "",
        count: count.count ?? 0,
        reacted: count.reacted ?? false,
      }));

      patchCachedEcho(queryClient, variables.echoId, (echo) => ({ ...echo, reactions }));
    },
  });
}

export interface LikeVariables {
  echoId: string;
  /** The state before this click: true means the user is removing the like. */
  liked: boolean;
}

/**
 * Like toggle with an optimistic patch. Visitors are not signed in, so this
 * never checks the session; the server's signed Visitor cookie identifies the
 * browser.
 */
export function useLikeMutation(options: { onError?: (error: unknown) => void } = {}) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ echoId, liked }: LikeVariables) =>
      liked ? api.echoes.unlike(echoId) : api.echoes.like(echoId),

    onMutate: async (variables) => {
      await queryClient.cancelQueries({ queryKey: echoKeys.all });
      const snapshots = queryClient.getQueriesData({ queryKey: echoKeys.all });

      patchCachedEcho(queryClient, variables.echoId, (echo) => ({
        ...echo,
        likes: {
          count: Math.max(echo.likes.count + (variables.liked ? -1 : 1), 0),
          liked: !variables.liked,
        },
      }));

      return { snapshots };
    },

    onError: (error, _variables, context) => {
      for (const [key, data] of context?.snapshots ?? []) {
        queryClient.setQueryData(key, data);
      }
      options.onError?.(error);
    },

    onSuccess: (updated, variables) => {
      const likes = presentEcho(updated).likes;
      patchCachedEcho(queryClient, variables.echoId, (echo) => ({ ...echo, likes }));
      void queryClient.invalidateQueries({ queryKey: echoKeys.likes(variables.echoId) });
    },
  });
}

/**
 * Every field the edit surface owns. Omitted fields keep their stored value;
 * `extension: null` clears the card.
 */
export interface UpdateEchoVariables {
  id: string;
  content: string;
  attachments?: EchoDraft["attachments"];
  tagIds?: string[];
  visibility?: Visibility;
  extension?: EchoExtensionDraft | null;
}

/** Publish a new Echo, then refresh every feed that could show it. */
export function useCreateEchoMutation(
  options: { onSuccess?: (echo: EchoView) => void; onError?: (error: unknown) => void } = {},
) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (draft: EchoDraft | string) =>
      presentEcho(
        await api.echoes.create(
          typeof draft === "string" ? { kind: "echo", content: draft } : draft,
        ),
      ),

    onSuccess: (echo) => {
      // Lists, tag counts, and the heatmap all derive from the Echo set; the
      // detail and reaction-catalog entries do not.
      void queryClient.invalidateQueries({ queryKey: echoKeys.lists() });
      void queryClient.invalidateQueries({ queryKey: echoKeys.activity() });
      void queryClient.invalidateQueries({ queryKey: echoKeys.tags() });
      options.onSuccess?.(echo);
    },

    onError: (error) => {
      options.onError?.(error);
    },
  });
}

export interface SaveArticleVariables {
  id: string;
  draft: EchoDraft;
  version: string;
}

/**
 * Autosave for the Article editor. The caller owns the full draft, so the
 * fresh wire Echo is returned for the editor's next optimistic-concurrency
 * write and the cached lists are patched in place.
 */
export function useSaveArticleMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, draft, version }: SaveArticleVariables) =>
      api.echoes.update(id, draft, version),

    onSuccess: (updated) => {
      const view = presentEcho(updated);
      patchCachedEcho(queryClient, view.id, () => view);
    },
  });
}

/** Publish an Article draft, then refresh the surfaces that filter by status. */
export function usePublishEchoMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) => api.echoes.publish(id),

    onSuccess: (updated) => {
      const view = presentEcho(updated);
      patchCachedEcho(queryClient, view.id, () => view);
      void queryClient.invalidateQueries({ queryKey: echoKeys.lists() });
      void queryClient.invalidateQueries({ queryKey: echoKeys.activity() });
      void queryClient.invalidateQueries({ queryKey: echoKeys.tags() });
    },
  });
}

/** Move a published Article back to draft, then refresh status-filtered lists. */
export function useUnpublishEchoMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) => api.echoes.unpublish(id),

    onSuccess: (updated) => {
      const view = presentEcho(updated);
      patchCachedEcho(queryClient, view.id, () => view);
      void queryClient.invalidateQueries({ queryKey: echoKeys.lists() });
      void queryClient.invalidateQueries({ queryKey: echoKeys.activity() });
      void queryClient.invalidateQueries({ queryKey: echoKeys.tags() });
    },
  });
}

/**
 * The update endpoint replaces the whole aggregate, so the fresh wire Echo is
 * read first and every field the dialog does not edit is sent back unchanged.
 */
export function useUpdateEchoMutation(
  options: { onSuccess?: () => void; onError?: (error: unknown) => void } = {},
) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (variables: UpdateEchoVariables) => {
      const current = await api.echoes.get(variables.id);

      const draft: EchoDraft = {
        kind: (current.kind as "echo" | "article" | undefined) ?? "echo",
        title: current.title,
        content: variables.content,
        layout: (current.layout || undefined) as Layout | undefined,
        visibility: variables.visibility ?? ((current.visibility || undefined) as Visibility | undefined),
        attachments:
          variables.attachments ??
          (current.attachments ?? [])
            .map((attachment) => ({
              fileId: attachment.file?.id ?? "",
              position: attachment.position,
              isCover: attachment.isCover ?? false,
            }))
            .filter((attachment) => attachment.fileId !== ""),
        tagIds:
          variables.tagIds ??
          (current.tags ?? []).map((tag) => tag.id ?? "").filter((tagId) => tagId !== ""),
        extension:
          variables.extension === undefined ? current.extension ?? undefined : variables.extension ?? undefined,
      };

      return api.echoes.update(variables.id, draft, String(current.version));
    },

    onSuccess: (updated, variables) => {
      const view = presentEcho(updated);
      patchCachedEcho(queryClient, view.id, () => view);
      queryClient.setQueryData(echoKeys.editor(variables.id), updated);
      options.onSuccess?.();
    },
    onError: (error) => options.onError?.(error),
  });
}

/** Delete removes the Echo from every cached page and drops its detail entry. */
export function useDeleteEchoMutation() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) => api.echoes.remove(id),

    onSuccess: (_data, id) => {
      queryClient.setQueriesData({ queryKey: echoKeys.lists() }, (data: unknown) => {
        if (!isPageData(data)) return data;
        return {
          ...data,
          pages: data.pages.map((page) => ({
            ...page,
            items: page.items.filter((echo) => echo.id !== id),
          })),
        };
      });
      queryClient.removeQueries({ queryKey: echoKeys.detail(id) });
      void queryClient.invalidateQueries({ queryKey: echoKeys.tags() });
      void queryClient.invalidateQueries({ queryKey: echoKeys.activity() });
    },
  });
}
