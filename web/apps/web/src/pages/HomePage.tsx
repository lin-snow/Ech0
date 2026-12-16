import { useInfiniteQuery } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { EmptyState } from "../components/ui/Page";
import { EchoComposer } from "../features/composer";
import {
  EchoCompactCard,
  EchoFeedRow,
  EchoSkeleton,
  connectFeedQuery,
  timelineQuery,
} from "../entities/echo";

/** The home's URL state: `?tab=circle` swaps the timeline for the Circle feed. */
export interface HomeSearch {
  tab?: "circle";
}

export interface HomePageProps {
  search: HomeSearch;
  /**
   * Renders the reading surface as the layer behind a panel: unavailable to
   * pointer and keyboard, and never tries to take focus.
   */
  background?: boolean;
}

/** The peer host, for the Circle card's second line. */
function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url.replace(/^https?:\/\//, "").replace(/\/$/, "");
  }
}

/**
 * The member home: the timeline at `/`. The Circle feed is the same surface one
 * URL away (`?tab=circle`, offered by the rail), so it names itself on arrival;
 * the timeline needs no title, it is what the home is.
 */
export function HomePage({ search, background = false }: HomePageProps) {
  const { t } = useTranslation();

  return (
    <div
      className="home-surface"
      inert={background || undefined}
      aria-hidden={background || undefined}
    >
      {search.tab === "circle" ? (
        <>
          <header className="home-header">
            <h1 className="home-header__title">{t("home.circle")}</h1>
          </header>
          <div className="home-feed">
            <CircleFeed />
          </div>
        </>
      ) : (
        <div className="home-feed">
          <EchoComposer />
          <TimelineFeed />
        </div>
      )}
    </div>
  );
}

function TimelineFeed() {
  const { t } = useTranslation();
  const { data, isPending, isError, refetch, fetchNextPage, hasNextPage, isFetchingNextPage } =
    useInfiniteQuery(timelineQuery);

  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const echoes = data?.pages.flatMap((page) => page.items) ?? [];

  useEffect(() => {
    const node = sentinelRef.current;
    if (!node || !hasNextPage) return;

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting) && !isFetchingNextPage) {
          void fetchNextPage();
        }
      },
      { rootMargin: "400px" },
    );

    observer.observe(node);
    return () => observer.disconnect();
  }, [fetchNextPage, hasNextPage, isFetchingNextPage]);

  return (
    <>
      <section className="flex flex-col" aria-busy={isPending}>
        {isPending ? (
          <>
            <EchoSkeleton />
            <EchoSkeleton />
            <EchoSkeleton />
          </>
        ) : isError ? (
          <div className="py-10 text-center text-sm text-muted">
            <p>{t("error.description")}</p>
            <button
              type="button"
              className="mt-3 rounded-control border border-line px-3 py-1.5 text-xs font-medium text-ink hover:border-line-strong"
              onClick={() => void refetch()}
            >
              {t("error.retry")}
            </button>
          </div>
        ) : echoes.length === 0 ? (
          <EmptyState label={t("timeline.empty")} />
        ) : (
          echoes.map((echo, index) => (
            <EchoFeedRow key={echo.id} echo={echo} priority={index < 2} />
          ))
        )}
      </section>

      {hasNextPage ? <div ref={sentinelRef} className="h-1" aria-hidden="true" /> : null}

      {isFetchingNextPage ? (
        <p className="py-4 text-center text-xs text-muted">{t("common.loading")}</p>
      ) : null}
    </>
  );
}

function CircleFeed() {
  const { t } = useTranslation();
  const { data, isPending, isError, refetch, fetchNextPage, hasNextPage, isFetchingNextPage } =
    useInfiniteQuery(connectFeedQuery);

  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const pages = data?.pages ?? [];
  const entries = pages.flatMap((page) => page.items);
  const errors = pages.flatMap((page) => page.errors);

  useEffect(() => {
    const node = sentinelRef.current;
    if (!node || !hasNextPage) return;

    const observer = new IntersectionObserver(
      (records) => {
        if (records.some((record) => record.isIntersecting) && !isFetchingNextPage) {
          void fetchNextPage();
        }
      },
      { rootMargin: "400px" },
    );

    observer.observe(node);
    return () => observer.disconnect();
  }, [fetchNextPage, hasNextPage, isFetchingNextPage]);

  return (
    <>
      {errors.length > 0 ? (
        <p className="hub-notice" role="status">
          {t("hub.partial", { count: errors.length })}
        </p>
      ) : null}

      {isPending ? (
        <>
          <EchoSkeleton />
          <EchoSkeleton />
        </>
      ) : isError ? (
        <div className="py-10 text-center text-sm text-muted">
          <p>{t("error.description")}</p>
          <button
            type="button"
            className="mt-3 rounded-control border border-line px-3 py-1.5 text-xs font-medium text-ink hover:border-line-strong"
            onClick={() => void refetch()}
          >
            {t("error.retry")}
          </button>
        </div>
      ) : entries.length === 0 ? (
        <EmptyState label={t("hub.empty")} />
      ) : (
        <div className="hub-grid">
          {entries.map((entry) => (
            <EchoCompactCard
              key={entry.key}
              echo={entry.view}
              peer={{
                name: entry.origin.name,
                host: hostOf(entry.origin.url),
                logoURL: entry.origin.logoUrl,
                href: entry.origin.url,
                remoteUrl: entry.remoteUrl,
              }}
            />
          ))}
        </div>
      )}

      {hasNextPage ? <div ref={sentinelRef} className="h-1" aria-hidden="true" /> : null}

      {isFetchingNextPage ? (
        <p className="py-4 text-center text-xs text-muted">{t("common.loading")}</p>
      ) : null}
    </>
  );
}
