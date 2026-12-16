import { useInfiniteQuery } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { ExploreShell } from "@/app/layouts/ExploreShell";
import { EmptyState } from "@/components/ui/Page";
import { EchoFeedRow, EchoSkeleton, echoListQuery } from "@/entities/echo";

/** Explore is explicitly the public stream, separate from the member home cache. */
const exploreQuery = echoListQuery({ visibility: "public" });

/**
 * The signed-out landing page: a flat, chronological read of the public
 * timeline. The shell owns the three regions; this page owns the feed rows.
 */
export function ExplorePage() {
  const { t } = useTranslation();
  const { data, isPending, isError, refetch, fetchNextPage, hasNextPage, isFetchingNextPage } =
    useInfiniteQuery(exploreQuery);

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
    <ExploreShell>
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
          <EmptyState label={t("explore.empty")} />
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
    </ExploreShell>
  );
}
