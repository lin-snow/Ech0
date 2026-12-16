import { useQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { EmptyState, PostSkeleton } from "../../../components/ui/Page";
import { EchoDetailView, echoDetailQuery } from "../../../entities/echo";
import { CommentSection } from "../../../features/comments";

export const Route = createFileRoute("/_public/articles/$articleId")({
  component: ArticlePage,
});

/** The Article reading surface. Drafts are visible only to their author. */
function ArticlePage() {
  const { t } = useTranslation();
  const { articleId } = Route.useParams();
  const navigate = Route.useNavigate();
  const { data: article, isPending, isError, refetch } = useQuery(echoDetailQuery(articleId));

  return (
    <>
      {isPending ? (
        <PostSkeleton />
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
      ) : article ? (
        <>
          <EchoDetailView echo={article} onDeleted={() => void navigate({ to: "/articles" })} />
          <CommentSection echoId={article.id} initialCount={article.commentCount} />
        </>
      ) : (
        <EmptyState label={t("error.kinds.notFound")} />
      )}
    </>
  );
}
