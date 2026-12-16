import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useSession } from "../api/session";
import { EmptyState, PageHeader } from "../components/ui/Page";
import { TagLink } from "../shared/ui/TagLink";
import { DeleteTagButton, tagListQuery } from "../features/tags";
import { isAdministrator } from "../lib/auth";

/**
 * The tag index. Tags are created where they are used, so this page stays a
 * browse-and-manage surface: every chip opens its feed, and an administrator
 * can remove a label without touching the Echoes that carried it.
 */
export function TagsPage() {
  const { t } = useTranslation();
  const { data: session } = useSession();
  const { data: tags = [], isPending, isError, refetch } = useQuery(tagListQuery);
  const canDelete = isAdministrator(session);

  return (
    <div className="page-stack">
      <PageHeader title={t("tags.title")} description={t("tags.description")} />

      {isPending ? (
        <p className="py-10 text-center text-sm text-muted">{t("common.loading")}</p>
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
      ) : tags.length === 0 ? (
        <EmptyState label={t("tags.empty")} />
      ) : (
        <ul className="tag-cloud">
          {tags.map((tag) => (
            <li key={tag.id} className="tag-cloud__item">
              <TagLink tag={tag} variant="chip" count={tag.usageCount} />
              {canDelete ? <DeleteTagButton tag={tag} /> : null}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
