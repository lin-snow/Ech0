import { Button } from "@ech0/ui/button";
import { useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
import { EmptyState } from "@/components/ui/Page";
import { inboxQuery, notificationKeys, unreadCountQuery, useAcknowledgeAll } from "../api";
import type { InboxFilter } from "../model";
import { NotificationRow } from "./NotificationRow";

const FILTERS = ["all", "unread"] as const satisfies readonly InboxFilter[];
const MAX_BADGE = 99;

/** The member inbox: two cursor streams, per-row read state, and a bell total. */
export function NotificationInbox() {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [filter, setFilter] = useState<InboxFilter>("all");
  const unreadOnly = filter === "unread";

  const { data: unreadCount = 0, isSuccess: unreadCountReady } = useQuery(unreadCountQuery);
  const {
    data,
    isPending,
    isError,
    error,
    refetch,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
  } = useInfiniteQuery(inboxQuery(unreadOnly));
  const acknowledgeAll = useAcknowledgeAll();

  const items = data?.pages.flatMap((page) => page.items) ?? [];
  const sentinelRef = useRef<HTMLDivElement | null>(null);

  // New rows arrive between polls; surface them instead of reloading under the
  // viewer's thumb. The baseline moves with every observation, so only a rise
  // counts as an arrival.
  const [arrivals, setArrivals] = useState(0);
  const seenUnread = useRef<number | null>(null);

  useEffect(() => {
    if (!unreadCountReady) return;
    const previous = seenUnread.current;
    if (previous !== null && unreadCount > previous) {
      setArrivals((current) => current + (unreadCount - previous));
    }
    seenUnread.current = unreadCount;
  }, [unreadCount, unreadCountReady]);

  useEffect(() => {
    const node = sentinelRef.current;
    if (!node || !hasNextPage) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting) && !isFetchingNextPage) {
          void fetchNextPage();
        }
      },
      { rootMargin: "320px" },
    );

    observer.observe(node);
    return () => observer.disconnect();
  }, [fetchNextPage, hasNextPage, isFetchingNextPage]);

  const incoming = Math.min(arrivals, unreadCount);
  const showArrivals = !unreadOnly && incoming > 0;

  const reloadNewest = () => {
    setArrivals(0);
    void queryClient.resetQueries({ queryKey: notificationKeys.inbox(unreadOnly) });
    void queryClient.invalidateQueries({ queryKey: notificationKeys.unreadCount() });
  };

  return (
    <>
      <nav
        className="sheet-tabs sheet-tabs--center x-scrollbar"
        aria-label={t("notifications.title")}
      >
        {FILTERS.map((value) => {
          const active = filter === value;
          const count = value === "unread" ? unreadCount : 0;
          return (
            <button
              key={value}
              type="button"
              className="sheet-tab"
              data-active={active || undefined}
              aria-pressed={active}
              onClick={() => setFilter(value)}
            >
              {t(`notifications.filters.${value}`)}
              {count > 0 ? (
                <span className="notif-tab-count" aria-hidden="true">
                  {count > MAX_BADGE ? `${MAX_BADGE}+` : count}
                </span>
              ) : null}
            </button>
          );
        })}
      </nav>

      <div className="sheet__body x-scrollbar">
        <div className="notif-toolbar">
          <span className="text-xs text-muted">
            {unreadCount > 0
              ? t("notifications.unreadCount", { total: unreadCount })
              : t("notifications.allRead")}
          </span>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={unreadCount === 0 || acknowledgeAll.isPending}
            onClick={() => acknowledgeAll.mutate()}
          >
            {t("notifications.actions.markAllRead")}
          </Button>
        </div>

        {showArrivals ? (
          <button type="button" className="notif-pill" onClick={reloadNewest}>
            {t("notifications.actions.newArrivals", { total: incoming })}
          </button>
        ) : null}

        {isPending ? (
          <ul className="notif-list" aria-busy="true" aria-label={t("notifications.title")}>
            {[0, 1, 2, 3].map((index) => (
              <NotificationSkeleton key={index} />
            ))}
          </ul>
        ) : isError ? (
          <div className="flex flex-col items-start gap-sm py-6" role="alert">
            <p className="text-sm text-muted">{t(errorMessageKey(error))}</p>
            <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>
              {t("notifications.actions.retry")}
            </Button>
          </div>
        ) : items.length === 0 ? (
          <EmptyState
            label={t(unreadOnly ? "notifications.empty.unread" : "notifications.empty.all")}
          />
        ) : (
          <>
            <ul className="notif-list">
              {items.map((item) => (
                <NotificationRow key={item.id} item={item} />
              ))}
            </ul>
            <div ref={sentinelRef} aria-hidden="true" />
            {isFetchingNextPage ? (
              <p className="py-3 text-center text-xs text-muted">{t("common.loading")}</p>
            ) : null}
          </>
        )}
      </div>
    </>
  );
}

function NotificationSkeleton() {
  return (
    <li className="notif-row" aria-hidden="true">
      <span className="size-8 shrink-0 animate-pulse bg-soft" />
      <span className="flex min-w-0 flex-1 flex-col gap-2">
        <span className="h-3.5 w-2/3 animate-pulse bg-soft" />
        <span className="h-3 w-11/12 animate-pulse bg-soft" />
      </span>
    </li>
  );
}
