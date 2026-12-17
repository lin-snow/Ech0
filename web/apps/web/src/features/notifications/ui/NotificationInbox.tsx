import { Button } from "@ech0/ui/button";
import { useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowUp, CheckCheck, CircleAlert, Inbox } from "lucide-react";
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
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

  const {
    data: unreadCount = 0,
    isPending: unreadCountPending,
    isSuccess: unreadCountReady,
  } = useQuery(unreadCountQuery);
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
  const bodyRef = useRef<HTMLDivElement | null>(null);
  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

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
    bodyRef.current?.scrollTo({ top: 0 });
  }, [filter]);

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

  const onTabKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    let nextIndex: number;
    switch (event.key) {
      case "ArrowRight":
        nextIndex = (index + 1) % FILTERS.length;
        break;
      case "ArrowLeft":
        nextIndex = (index - 1 + FILTERS.length) % FILTERS.length;
        break;
      case "Home":
        nextIndex = 0;
        break;
      case "End":
        nextIndex = FILTERS.length - 1;
        break;
      default:
        return;
    }
    event.preventDefault();
    const nextFilter = FILTERS[nextIndex];
    if (!nextFilter) return;
    setFilter(nextFilter);
    tabRefs.current[nextIndex]?.focus();
  };

  const reloadNewest = () => {
    setArrivals(0);
    void queryClient.resetQueries({ queryKey: notificationKeys.inbox(unreadOnly) });
    void queryClient.invalidateQueries({ queryKey: notificationKeys.unreadCount() });
  };

  return (
    <>
      <div className="sheet-tabs notif-tabs-bar">
        <div className="notif-tabs" role="tablist" aria-label={t("notifications.title")}>
          {FILTERS.map((value, index) => {
            const active = filter === value;
            const count = value === "unread" ? unreadCount : 0;
            return (
              <button
                key={value}
                ref={(node) => {
                  tabRefs.current[index] = node;
                }}
                id={`notifications-tab-${value}`}
                type="button"
                role="tab"
                className="notif-tab"
                data-active={active || undefined}
                aria-selected={active}
                aria-controls="notifications-panel"
                tabIndex={active ? 0 : -1}
                onClick={() => setFilter(value)}
                onKeyDown={(event) => onTabKeyDown(event, index)}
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
        </div>
      </div>

      <div
        ref={bodyRef}
        id="notifications-panel"
        role="tabpanel"
        aria-labelledby={`notifications-tab-${filter}`}
        className="sheet__body notif-body x-scrollbar"
      >
        <div className="notif-toolbar">
          {unreadCountPending ? (
            <span className="h-3.5 w-16 animate-pulse rounded-full bg-soft" aria-hidden="true" />
          ) : (
            <>
              <span className="notif-summary">
                {unreadCount > 0 ? (
                  <span className="notif-summary__dot" aria-hidden="true" />
                ) : null}
                {unreadCount > 0
                  ? t("notifications.unreadCount", { total: unreadCount })
                  : t("notifications.allRead")}
              </span>
              {unreadCount > 0 ? (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={acknowledgeAll.isPending}
                  onClick={() => acknowledgeAll.mutate()}
                >
                  {t("notifications.actions.markAllRead")}
                </Button>
              ) : null}
            </>
          )}
        </div>

        {showArrivals ? (
          <div className="notif-arrivals">
            <button type="button" className="notif-pill" onClick={reloadNewest}>
              <ArrowUp size={13} strokeWidth={2} aria-hidden="true" />
              {t("notifications.actions.newArrivals", { total: incoming })}
            </button>
          </div>
        ) : null}

        {isPending ? (
          <ul className="notif-list" aria-busy="true" aria-label={t("notifications.title")}>
            {[0, 1, 2, 3].map((index) => (
              <NotificationSkeleton key={index} />
            ))}
          </ul>
        ) : isError ? (
          <div className="notif-state" role="alert">
            <span className="notif-state__icon notif-state__icon--danger" aria-hidden="true">
              <CircleAlert size={18} strokeWidth={1.75} />
            </span>
            <p className="notif-state__title">{t(errorMessageKey(error))}</p>
            <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>
              {t("notifications.actions.retry")}
            </Button>
          </div>
        ) : items.length === 0 ? (
          <NotificationEmpty unreadOnly={unreadOnly} onShowAll={() => setFilter("all")} />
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

function NotificationEmpty({
  unreadOnly,
  onShowAll,
}: {
  unreadOnly: boolean;
  onShowAll: () => void;
}) {
  const { t } = useTranslation();
  const Icon = unreadOnly ? CheckCheck : Inbox;

  return (
    <div className="notif-state">
      <span className="notif-state__icon" aria-hidden="true">
        <Icon size={18} strokeWidth={1.75} />
      </span>
      <p className="notif-state__title">
        {t(unreadOnly ? "notifications.empty.unread" : "notifications.empty.all")}
      </p>
      <p className="notif-state__hint">{t("notifications.description")}</p>
      {unreadOnly ? (
        <Button type="button" variant="outline" size="sm" onClick={onShowAll}>
          {t("notifications.actions.viewAll")}
        </Button>
      ) : null}
    </div>
  );
}

function NotificationSkeleton() {
  return (
    <li className="notif-row" aria-hidden="true">
      <span className="size-9 shrink-0 animate-pulse rounded-full bg-soft" />
      <span className="flex min-w-0 flex-1 flex-col gap-2 pt-0.5">
        <span className="h-3.5 w-2/3 animate-pulse rounded-full bg-soft" />
        <span className="h-3 w-11/12 animate-pulse rounded-full bg-soft" />
      </span>
    </li>
  );
}
