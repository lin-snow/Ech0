import { cn } from "@ech0/ui/cn";
import { useTranslation } from "react-i18next";
import { formatRelativeTime } from "@/lib/date";
import type { EchoView } from "../model/types";
import { EchoDetailLink } from "./EchoDetailLink";

export interface EchoMinimalRowProps {
  echo: EchoView;
  className?: string;
}

/**
 * One result in a list of many: a label and where it came from, nothing else.
 *
 * Search and other compact indexes use this so a hit stays scannable instead
 * of becoming a second feed.
 */
export function EchoMinimalRow({ echo, className }: EchoMinimalRowProps) {
  const { i18n } = useTranslation();
  const time = echo.publishedTime || echo.createTime;

  return (
    <EchoDetailLink
      echo={echo}
      className={cn(
        "flex flex-col gap-2xs border-b border-line py-sm transition-colors hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink",
        className,
      )}
    >
      <span className="line-clamp-2 text-feed text-ink">{echo.title || echo.content}</span>
      <span className="flex items-center gap-xs text-micro text-muted">
        {echo.author.displayName}
        <span aria-hidden="true">·</span>
        <time dateTime={time}>{formatRelativeTime(time, i18n.language)}</time>
      </span>
    </EchoDetailLink>
  );
}
