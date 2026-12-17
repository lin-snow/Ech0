import { cn } from "@ech0/ui/cn";
import { Link, useNavigate } from "@tanstack/react-router";
import type { MouseEvent } from "react";
import { useTranslation } from "react-i18next";
import { formatDateTime, formatDay } from "@/lib/date";
import { Avatar } from "@/shared/ui/Avatar";
import type { EchoView } from "../model/types";
import { EchoActions } from "./EchoActions";
import { EchoArticleCard } from "./EchoArticleCard";
import { EchoCardBody } from "./EchoCardBody";
import { EchoMenu } from "./EchoMenu";
import { ownsClick } from "./rowClick";

export interface EchoFeedRowProps {
  echo: EchoView;
  /** Above-the-fold rows load their media eagerly; the rest stay lazy. */
  priority?: boolean;
  className?: string;
}

/**
 * One Echo on a timeline: who wrote it, the body, and what a reader can
 * do with it, separated from its neighbour by a hairline only.
 *
 * The whole row opens the thread, except when the click landed on something
 * that already has its own destination, and except while text is selected.
 */
export function EchoFeedRow({ echo, priority = false, className }: EchoFeedRowProps) {
  const navigate = useNavigate();
  const { t, i18n } = useTranslation();
  const time = echo.publishedTime || echo.createTime;

  const openThread = (event: MouseEvent<HTMLElement>) => {
    if (ownsClick(event)) return;
    if (window.getSelection()?.toString()) return;

    if (echo.kind === "article") {
      void navigate({ to: "/articles/$articleId", params: { articleId: echo.id } });
      return;
    }
    void navigate({ to: "/echo/$echoId", params: { echoId: echo.id } });
  };

  return (
    <article
      className={cn(
        "relative cursor-pointer px-lg pt-3.5 pb-md",
        "before:pointer-events-none before:absolute before:inset-x-[0.5px] before:bottom-0 before:h-px",
        "before:shadow-[inset_0_-0.5px_0_0_var(--border-divider)] before:content-['']",
        className,
      )}
      onClick={openThread}
    >
      <div className="flex items-start gap-md">
        <div className="flex w-avatar-column shrink-0 justify-center">
          <Link
            to="/u/$username"
            params={{ username: echo.author.username }}
            aria-label={echo.author.displayName}
            className="block rounded-pill focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
          >
            <Avatar src={echo.author.avatarUrl || undefined} className="size-avatar" />
          </Link>
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-2xs pe-2.5">
          <header className="flex h-[27px] items-center gap-[5px]">
            <div className="flex min-w-0 flex-1 items-center gap-[5px]">
              <Link
                to="/u/$username"
                params={{ username: echo.author.username }}
                className="truncate text-feed leading-[27px] font-semibold text-ink hover:underline"
              >
                {echo.author.displayName}
              </Link>
              {echo.kind === "article" ? (
                <>
                  <Link
                    to="/u/$username"
                    params={{ username: echo.author.username }}
                    className="min-w-0 truncate text-meta text-muted hover:text-ink hover:underline"
                  >
                    @{echo.author.username}
                  </Link>
                  {time ? (
                    <>
                      <span aria-hidden="true" className="shrink-0 text-meta text-muted">
                        ·
                      </span>
                      <time
                        dateTime={time}
                        title={formatDateTime(time, i18n.language)}
                        className="shrink-0 text-meta text-muted"
                      >
                        {formatDay(time, i18n.language)}
                      </time>
                    </>
                  ) : null}
                </>
              ) : null}
              {echo.status === "draft" ? (
                <span className="shrink-0 border border-line px-1 text-micro text-muted">
                  {t("echoCard.draft")}
                </span>
              ) : null}
            </div>
            <EchoMenu echo={echo} className="-me-2.5 shrink-0" />
          </header>

          {echo.kind === "article" ? (
            <EchoArticleCard echo={echo} priority={priority} />
          ) : (
            <EchoCardBody echo={echo} density="feed" clamp priority={priority} />
          )}

          <EchoActions echo={echo} className="-ms-2.5 mt-1.5" />
        </div>
      </div>
    </article>
  );
}
