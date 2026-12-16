import { cn } from "@ech0/ui/cn";
import { Clock, FileText } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { EchoView } from "../model/types";
import { EchoDetailLink } from "./EchoDetailLink";

export interface EchoArticleCardProps {
  echo: EchoView;
  /** Above-the-fold rows load their cover eagerly; the rest stay lazy. */
  priority?: boolean;
  className?: string;
}

/**
 * An Article on a timeline: its cover when set, title, derived excerpt, and
 * reading time. The full body stays on the reading page.
 */
export function EchoArticleCard({ echo, priority = false, className }: EchoArticleCardProps) {
  const { t } = useTranslation();
  const title = echo.title.trim();
  const hasCover = echo.coverUrl !== "";

  return (
    <div
      className={cn(
        "overflow-hidden rounded-media border border-line bg-surface transition-colors",
        "hover:border-line-strong",
        className,
      )}
    >
      {hasCover ? (
        <div className="relative aspect-[5/2] w-full overflow-hidden bg-soft">
          <img
            src={echo.coverUrl}
            alt={title}
            loading={priority ? "eager" : "lazy"}
            decoding="async"
            className="size-full object-cover"
          />
          <div aria-hidden="true" className="echo-article-card__scrim" />
          <span className="echo-article-card__badge">
            <FileText className="size-3" aria-hidden="true" />
            {t("echoCard.article")}
          </span>
        </div>
      ) : null}

      <div className="flex flex-col gap-xs px-md py-md">
        {!hasCover ? (
          <span className="inline-flex w-fit items-center gap-1 rounded-pill bg-soft px-2 py-0.5 text-micro font-medium text-ink-2">
            <FileText className="size-3" aria-hidden="true" />
            {t("echoCard.article")}
          </span>
        ) : null}

        {title ? (
          <EchoDetailLink
            echo={echo}
            className="line-clamp-2 text-title font-semibold tracking-title text-ink hover:underline"
          >
            {title}
          </EchoDetailLink>
        ) : null}

        {echo.excerpt ? (
          <p className="line-clamp-3 text-feed leading-relaxed text-ink-2">{echo.excerpt}</p>
        ) : null}

        <div className="mt-2xs flex flex-wrap items-center gap-x-2 gap-y-1 text-micro text-muted">
          <span className="inline-flex items-center gap-1">
            <Clock className="size-3" aria-hidden="true" />
            {t("echoCard.readingTime", { count: echo.readingMinutes })}
          </span>
          {echo.isPrivate ? (
            <>
              <span aria-hidden="true">·</span>
              <span>{t("echoCard.private")}</span>
            </>
          ) : null}
        </div>
      </div>
    </div>
  );
}
