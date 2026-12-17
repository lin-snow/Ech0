import type { InfiniteData, QueryClient, QueryKey } from "@tanstack/react-query";
import {
  infiniteQueryOptions,
  queryOptions,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import type {
  Notification,
  NotificationCategory,
  NotificationChannel,
  NotificationPage,
  NotificationPreference,
} from "@ech0/api-client";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey, isSessionStale } from "@/api/errors";
import { toast } from "@/lib/toast";

const PAGE_SIZE = 20;
const UNREAD_POLL_MS = 60_000;
const PREFERENCE_STALE_MS = 5 * 60_000;

/** Inbox filters are separate cursor streams; the token is bound to one. */
const FILTERS = [false, true] as const;

export const notificationKeys = {
  all: ["notifications"] as const,
  unreadCount: () => [...notificationKeys.all, "unread-count"] as const,
  inbox: (unreadOnly: boolean) => [...notificationKeys.all, "inbox", { unreadOnly }] as const,
  preferences: () => [...notificationKeys.all, "preferences"] as const,
};

/** The bell count: polled in the foreground, never the whole list. */
export const unreadCountQuery = queryOptions({
  queryKey: notificationKeys.unreadCount(),
  queryFn: () => api.notifications.countUnread(),
  staleTime: UNREAD_POLL_MS,
  refetchInterval: UNREAD_POLL_MS,
  refetchIntervalInBackground: false,
  refetchOnWindowFocus: true,
});

export const inboxQuery = (unreadOnly: boolean) =>
  infiniteQueryOptions({
    queryKey: notificationKeys.inbox(unreadOnly),
    queryFn: ({ pageParam }) =>
      api.notifications.query({
        pageSize: PAGE_SIZE,
        pageToken: pageParam || undefined,
        unreadOnly,
      }),
    initialPageParam: "",
    getNextPageParam: (last) => last.nextPageToken || undefined,
    staleTime: 30_000,
  });

export const notificationPreferencesQuery = queryOptions({
  queryKey: notificationKeys.preferences(),
  queryFn: () => api.notifications.preferences(),
  staleTime: PREFERENCE_STALE_MS,
});

type InboxSnapshot = readonly (readonly [QueryKey, InfiniteData<NotificationPage> | undefined])[];

function snapshotInbox(queryClient: QueryClient): InboxSnapshot {
  return FILTERS.map((unreadOnly) => {
    const key = notificationKeys.inbox(unreadOnly);
    return [key, queryClient.getQueryData<InfiniteData<NotificationPage>>(key)] as const;
  });
}

function restoreInbox(queryClient: QueryClient, snapshot: InboxSnapshot) {
  for (const [key, data] of snapshot) queryClient.setQueryData(key, data);
}

/** Replace the row wherever it is still loaded; a vanished row stays gone. */
function replaceRow(queryClient: QueryClient, notification: Notification) {
  for (const unreadOnly of FILTERS) {
    const key = notificationKeys.inbox(unreadOnly);
    queryClient.setQueryData<InfiniteData<NotificationPage>>(key, (data) =>
      data
        ? {
            ...data,
            pages: data.pages.map((page) => ({
              ...page,
              items: page.items.map((item) => (item.id === notification.id ? notification : item)),
            })),
          }
        : data,
    );
  }
}

function markReadLocally(queryClient: QueryClient, id: string, readTime: string) {
  for (const unreadOnly of FILTERS) {
    const key = notificationKeys.inbox(unreadOnly);
    queryClient.setQueryData<InfiniteData<NotificationPage>>(key, (data) =>
      data
        ? {
            ...data,
            pages: data.pages.map((page) => ({
              ...page,
              items: page.items.flatMap((item) => {
                if (item.id !== id) return [item];
                if (unreadOnly) return [];
                return [item.readTime ? item : { ...item, readTime }];
              }),
            })),
          }
        : data,
    );
  }
}

function markAllLocally(queryClient: QueryClient, readTime: string) {
  for (const unreadOnly of FILTERS) {
    const key = notificationKeys.inbox(unreadOnly);
    queryClient.setQueryData<InfiniteData<NotificationPage>>(key, (data) => {
      if (!data) return data;
      if (unreadOnly) {
        return { pages: [{ items: [], nextPageToken: "" }], pageParams: [data.pageParams[0]] };
      }
      return {
        ...data,
        pages: data.pages.map((page) => ({
          ...page,
          items: page.items.map((item) => (item.readTime ? item : { ...item, readTime })),
        })),
      };
    });
  }
}

/**
 * Mark one row read. The unread stream drops it immediately; the all stream
 * keeps it with the timestamp. A repeated acknowledge is a server no-op, so the
 * final count always comes back from the server.
 */
export function useAcknowledgeNotification() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (id: string) => api.notifications.acknowledge(id),
    onMutate: async (id) => {
      await queryClient.cancelQueries({ queryKey: notificationKeys.all });
      const previousCount = queryClient.getQueryData<number>(notificationKeys.unreadCount());
      const previousInbox = snapshotInbox(queryClient);

      markReadLocally(queryClient, id, new Date().toISOString());
      queryClient.setQueryData<number>(notificationKeys.unreadCount(), (count) =>
        Math.max(0, (count ?? 0) - 1),
      );

      return { previousCount, previousInbox };
    },
    onError: (error, _id, context) => {
      if (context) {
        queryClient.setQueryData(notificationKeys.unreadCount(), context.previousCount);
        restoreInbox(queryClient, context.previousInbox);
      }
      if (!isSessionStale(error)) toast.error(t("error.title"), t(errorMessageKey(error)));
    },
    onSuccess: (notification) => {
      replaceRow(queryClient, notification);
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: notificationKeys.unreadCount() });
    },
  });
}

/** Mark every row read. The unread stream starts over from an empty first page. */
export function useAcknowledgeAll() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: () => api.notifications.acknowledgeAll(),
    onMutate: async () => {
      await queryClient.cancelQueries({ queryKey: notificationKeys.all });
      const previousCount = queryClient.getQueryData<number>(notificationKeys.unreadCount());
      const previousInbox = snapshotInbox(queryClient);

      markAllLocally(queryClient, new Date().toISOString());
      queryClient.setQueryData<number>(notificationKeys.unreadCount(), 0);

      return { previousCount, previousInbox };
    },
    onError: (error, _variables, context) => {
      if (context) {
        queryClient.setQueryData(notificationKeys.unreadCount(), context.previousCount);
        restoreInbox(queryClient, context.previousInbox);
      }
      if (!isSessionStale(error)) toast.error(t("error.title"), t(errorMessageKey(error)));
    },
    onSuccess: () => {
      // The emptied page was optimistic; restart the stream on server truth.
      void queryClient.resetQueries({ queryKey: notificationKeys.inbox(true) });
      void queryClient.invalidateQueries({ queryKey: notificationKeys.unreadCount() });
    },
  });
}

export interface ConfigurePreferenceInput {
  category: NotificationCategory;
  channel: NotificationChannel;
  /** Omit to clear the override and follow the instance policy again. */
  enabled?: boolean;
}

/** One row of the preference matrix; the server returns the effective state. */
export function useConfigurePreference() {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: (input: ConfigurePreferenceInput) => api.notifications.configurePreference(input),
    onMutate: async (input) => {
      await queryClient.cancelQueries({ queryKey: notificationKeys.preferences() });
      const previous = queryClient.getQueryData<NotificationPreference[]>(
        notificationKeys.preferences(),
      );

      queryClient.setQueryData<NotificationPreference[]>(
        notificationKeys.preferences(),
        (preferences) =>
          preferences?.map((preference) =>
            preference.category === input.category && preference.channel === input.channel
              ? {
                  ...preference,
                  enabled: input.enabled ?? preference.siteEnabled,
                  overridden: input.enabled !== undefined,
                }
              : preference,
          ),
      );

      return { previous };
    },
    onError: (error, _input, context) => {
      queryClient.setQueryData(notificationKeys.preferences(), context?.previous);
      if (!isSessionStale(error)) toast.error(t("error.title"), t(errorMessageKey(error)));
    },
    onSuccess: (preference) => {
      queryClient.setQueryData<NotificationPreference[]>(
        notificationKeys.preferences(),
        (preferences) =>
          preferences?.map((item) =>
            item.category === preference.category && item.channel === preference.channel
              ? preference
              : item,
          ),
      );
    },
  });
}
