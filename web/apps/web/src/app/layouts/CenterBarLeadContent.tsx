import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ArrowLeft, Compass, Info, Search, ShieldCheck, Tags } from "lucide-react";
import { useTranslation } from "react-i18next";
import { tagListQuery } from "@/features/tags";
import type { CenterBarLead } from "./useCenterBarLead";

/**
 * The centre bar's route-specific leading content: a back link on detail
 * routes, or the page title where the route has no in-column PageHeader.
 */
export function CenterBarLeadContent({ lead }: { lead: CenterBarLead }) {
  const { t } = useTranslation();

  if (lead.kind === "back") {
    return (
      <Link to={lead.to} className="center-back">
        <ArrowLeft size={18} strokeWidth={1.8} aria-hidden="true" />
        <span>{lead.label}</span>
      </Link>
    );
  }

  if (lead.kind === "tag") {
    return <TagBarLead tagId={lead.tagId} />;
  }

  const title =
    lead.kind === "search"
      ? { icon: Search, label: t("search.title") }
      : lead.kind === "explore"
        ? { icon: Compass, label: t("explore.title") }
        : lead.kind === "about"
          ? { icon: Info, label: t("about.title") }
          : lead.kind === "privacy"
            ? { icon: ShieldCheck, label: t("privacy.title") }
            : { icon: Tags, label: t("tags.title") };
  const Icon = title.icon;

  return (
    <h1 className="center-title">
      <Icon className="center-title__icon" size={18} strokeWidth={1.8} aria-hidden="true" />
      <span className="center-title__label">{title.label}</span>
    </h1>
  );
}

/**
 * The tag detail bar: the index's back link, then the tag and its echo count
 * on the same line, so the feed starts immediately below the bar.
 */
function TagBarLead({ tagId }: { tagId: string }) {
  const { t } = useTranslation();
  const { data: tags = [] } = useQuery(tagListQuery);
  const tag = tags.find((item) => item.id === tagId);

  return (
    <div className="center-tag">
      <Link to="/tags" className="center-back">
        <ArrowLeft size={18} strokeWidth={1.8} aria-hidden="true" />
        <span>{t("tags.all")}</span>
      </Link>
      <span className="center-tag__rule" aria-hidden="true" />
      {tag ? (
        <>
          <h1 className="center-tag__title">
            <span className="center-tag__hash">#</span>
            <span className="center-tag__label">{tag.label}</span>
          </h1>
          <span className="center-tag__count">
            {t("tags.count", { count: tag.usageCount })}
          </span>
        </>
      ) : (
        <h1 className="center-tag__title">
          <span className="center-tag__label">{t("tags.title")}</span>
        </h1>
      )}
    </div>
  );
}
