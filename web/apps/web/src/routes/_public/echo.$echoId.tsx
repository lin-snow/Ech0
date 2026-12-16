import { createFileRoute } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { EmptyState, PostSkeleton } from "../../components/ui/Page";
import { EchoDetailView, echoDetailQuery } from "../../entities/echo";
import { CommentSection } from "../../features/comments";

export const Route = createFileRoute("/_public/echo/$echoId")({
  component: EchoPage,
});

function EchoPage() {
  const { t } = useTranslation();
  const { echoId } = Route.useParams();
  const navigate = Route.useNavigate();
  const { data: echo, isPending, isError, refetch } = useQuery(echoDetailQuery(echoId));

  useEffect(() => {
    if (echo?.kind === "article") {
      void navigate({
        to: "/articles/$articleId",
        params: { articleId: echo.id },
        hash: window.location.hash.slice(1) || undefined,
        replace: true,
      });
    }
  }, [echo, navigate]);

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
      ) : echo ? (
        <>
          <EchoDetailView echo={echo} onDeleted={() => void navigate({ to: "/" })} />
          <CommentSection echoId={echo.id} initialCount={echo.commentCount} />
        </>
      ) : (
        <EmptyState label={t("error.kinds.notFound")} />
      )}
    </>
  );
}
