import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Link, useParams } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { EmptyState, PageHeader, PostSkeleton } from "../components/ui/Page";
import { EchoFeedRow, EchoSkeleton, echoListQuery } from "../entities/echo";
import { tagListQuery } from "../features/tags";

/**
 * One tag's feed. The URL is canonical for members and visitors alike: the
 * Echo query carries the viewer's visibility, so the same link shows a
 * signed-in member the Space and a visitor only its public Echoes.
 */
export function TagPage() {
  const { t } = useTranslation();
  const { tagId } = useParams({ from: "/_public/tags/$tagId" });
  const tagsQuery = useQuery(tagListQuery);
  const tag = tagsQuery.data?.find((item) => item.id === tagId);

  const feed = useInfiniteQuery({
    ...echoListQuery({ tagIds: [tagId] }),
    enabled: Boolean(tag),
  });
  const sentinelRef = useRef<HTMLDivElement | null>(null);
  const echoes = feed.data?.pages.flatMap((page) => page.items) ?? [];
  const { fetchNextPage, hasNextPage, isFetchingNextPage } = feed;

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

  const retry = () => {
    void tagsQuery.refetch();
    if (tag) void feed.refetch();
  };

  return (
    <div className="page-stack">
      <Link
        to="/tags"
        className="inline-flex items-center gap-1.5 text-sm text-muted transition-colors hover:text-ink"
      >
        <ArrowLeft size={16} aria-hidden="true" />
        {t("tags.all")}
      </Link>

      {tagsQuery.isPending ? (
        <>
          <PostSkeleton />
          <PostSkeleton />
        </>
      ) : tagsQuery.isError ? (
        <div className="py-10 text-center text-sm text-muted">
          <p>{t("error.description")}</p>
          <button
            type="button"
            className="mt-3 rounded-control border border-line px-3 py-1.5 text-xs font-medium text-ink hover:border-line-strong"
            onClick={retry}
          >
            {t("error.retry")}
          </button>
        </div>
      ) : !tag ? (
        <EmptyState label={t("tags.notFound")} />
      ) : (
        <>
          <PageHeader
            title={`#${tag.label}`}
            description={t("tags.count", { count: tag.usageCount })}
          />

          <section className="flex flex-col" aria-busy={feed.isPending}>
            {feed.isPending ? (
              <>
                <EchoSkeleton />
                <EchoSkeleton />
                <EchoSkeleton />
              </>
            ) : feed.isError ? (
              <div className="py-10 text-center text-sm text-muted">
                <p>{t("error.description")}</p>
                <button
                  type="button"
                  className="mt-3 rounded-control border border-line px-3 py-1.5 text-xs font-medium text-ink hover:border-line-strong"
                  onClick={() => void feed.refetch()}
                >
                  {t("error.retry")}
                </button>
              </div>
            ) : echoes.length === 0 ? (
              <EmptyState label={t("tags.emptyFeed")} />
            ) : (
              echoes.map((echo, index) => (
                <EchoFeedRow key={echo.id} echo={echo} priority={index < 2} />
              ))
            )}
          </section>

          {feed.hasNextPage ? <div ref={sentinelRef} className="h-1" aria-hidden="true" /> : null}

          {feed.isFetchingNextPage ? (
            <p className="py-4 text-center text-xs text-muted">{t("common.loading")}</p>
          ) : null}
        </>
      )}
    </div>
  );
}
