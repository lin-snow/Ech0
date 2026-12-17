import { useInfiniteQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { sessionQuery, useSession } from "../../../api/session";
import { EmptyState, PageHeader } from "../../../components/ui/Page";
import { EchoFeedRow, EchoSkeleton, echoListQuery } from "../../../entities/echo";
import { ArticleStudio } from "../../../features/article";

const publishedQuery = echoListQuery({ kind: "article", status: "published" });
const draftsQuery = echoListQuery({ kind: "article", status: "draft", mine: true });

export const Route = createFileRoute("/_public/articles/")({
  validateSearch: (search: Record<string, unknown>): { article?: string } => ({
    article: typeof search.article === "string" && search.article ? search.article : undefined,
  }),
  beforeLoad: async ({ context }) => {
    await context.queryClient.ensureQueryData(sessionQuery);
  },
  component: ArticlesPage,
});

/**
 * Signed-in authors get the Article studio; visitors still see the public
 * Archive of published Articles.
 */
function ArticlesPage() {
  const { data: session } = useSession();
  const { article } = Route.useSearch();
  if (session?.user?.id) {
    return <ArticleStudio key={article ?? "studio"} initialArticleId={article} />;
  }
  return <ArticlesArchive />;
}

/**
 * The public Archive lists published Articles. A signed-in author sees their
 * own drafts in a separate stream, so the public list never waits on a
 * session and a draft never leaks into the shared cursor.
 */
function ArticlesArchive() {
  const { t } = useTranslation();
  const { data: session } = useSession();
  const [tab, setTab] = useState<"published" | "drafts">("published");
  const draftsEnabled = Boolean(session?.user?.id);
  const showDrafts = draftsEnabled && tab === "drafts";

  const published = useInfiniteQuery(publishedQuery);
  const drafts = useInfiniteQuery({ ...draftsQuery, enabled: draftsEnabled });
  const active = showDrafts ? drafts : published;
  const items = active.data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <div className="page-stack">
      <PageHeader
        title={t("articles.title")}
        description={t("articles.archiveDescription")}
      />

      {draftsEnabled ? (
        <div role="tablist" className="flex gap-1 border-b border-line pb-2">
          <button
            type="button"
            role="tab"
            aria-selected={!showDrafts}
            onClick={() => setTab("published")}
            className="rounded-control px-3 py-1.5 text-xs font-medium aria-selected:bg-surface aria-selected:text-ink"
          >
            {t("articles.publishedTab")}
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={showDrafts}
            onClick={() => setTab("drafts")}
            className="rounded-control px-3 py-1.5 text-xs font-medium aria-selected:bg-surface aria-selected:text-ink"
          >
            {t("articles.draftsTab")}
          </button>
        </div>
      ) : null}

      <section className="flex flex-col" aria-busy={active.isPending}>
        {active.isPending ? (
          <>
            <EchoSkeleton />
            <EchoSkeleton />
          </>
        ) : active.isError ? (
          <div className="py-10 text-center text-sm text-muted">
            <p>{t("error.description")}</p>
            <button
              type="button"
              className="mt-3 rounded-control border border-line px-3 py-1.5 text-xs font-medium text-ink hover:border-line-strong"
              onClick={() => void active.refetch()}
            >
              {t("error.retry")}
            </button>
          </div>
        ) : items.length === 0 ? (
          <EmptyState label={showDrafts ? t("articles.noDrafts") : t("articles.empty")} />
        ) : (
          items.map((echo, index) =>
            showDrafts ? (
              <EchoFeedRow key={echo.id} echo={echo} />
            ) : (
              <EchoFeedRow key={echo.id} echo={echo} priority={index < 2} />
            ),
          )
        )}
      </section>

      {active.hasNextPage ? (
        <button
          type="button"
          className="mx-auto rounded-control border border-line px-3 py-1.5 text-xs text-ink hover:border-line-strong"
          disabled={active.isFetchingNextPage}
          onClick={() => void active.fetchNextPage()}
        >
          {active.isFetchingNextPage ? t("common.loading") : t("common.more")}
        </button>
      ) : null}
    </div>
  );
}
