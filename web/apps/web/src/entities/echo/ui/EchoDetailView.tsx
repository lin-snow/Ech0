import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { formatDateTime } from "@/lib/date";
import { Avatar } from "@/shared/ui/Avatar";
import { TagLinks } from "@/shared/ui/TagLink";
import type { EchoView } from "../model/types";
import { EchoActions } from "./EchoActions";
import { EchoCardBody } from "./EchoCardBody";
import { EchoMenu } from "./EchoMenu";
import { EchoVisibilityBadge } from "./EchoVisibilityBadge";

export interface EchoDetailViewProps {
  echo: EchoView;
  /** Called after the Echo was deleted so the page can leave the thread. */
  onDeleted?: () => void;
  className?: string;
}

/**
 * The reading surface for one Echo: the same body as the timeline, unclipped,
 * with the full timestamp, its tags, and its thread actions attached.
 */
export function EchoDetailView({ echo, onDeleted, className }: EchoDetailViewProps) {
  const { i18n } = useTranslation();

  return (
    <article className={className}>
      <header className="flex items-start gap-md">
        <Link
          to="/u/$username"
          params={{ username: echo.author.username }}
          aria-label={echo.author.displayName}
          className="shrink-0 rounded-pill focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
        >
          <Avatar src={echo.author.avatarUrl || undefined} className="size-10 shrink-0" />
        </Link>
        <div className="min-w-0 flex-1">
          <Link
            to="/u/$username"
            params={{ username: echo.author.username }}
            className="block truncate text-compact font-medium text-ink hover:underline"
          >
            {echo.author.displayName}
          </Link>
          <div className="flex min-w-0 flex-wrap items-center gap-xs text-meta text-muted">
            <Link
              to="/u/$username"
              params={{ username: echo.author.username }}
              className="truncate hover:text-ink hover:underline"
            >
              @{echo.author.username}
            </Link>
            <span aria-hidden="true">·</span>
            <time dateTime={echo.publishedTime || echo.createTime}>
              {formatDateTime(echo.publishedTime || echo.createTime, i18n.language)}
            </time>
            <span aria-hidden="true">·</span>
            <EchoVisibilityBadge visibility={echo.visibility} />
          </div>
        </div>
        <EchoMenu echo={echo} onDeleted={onDeleted} className="shrink-0" />
      </header>

      <EchoCardBody echo={echo} className="mt-lg" showPrivateNote={false} />

      {echo.tags.length > 0 ? <TagLinks tags={echo.tags} className="mt-xl" /> : null}

      <footer className="mt-lg">
        <EchoActions echo={echo} commentsAsLink={false} />
      </footer>
    </article>
  );
}
