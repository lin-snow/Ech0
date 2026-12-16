import { cn } from "@ech0/ui/cn";
import { ArrowUpRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { formatDateTime, formatRelativeTime } from "@/lib/date";
import { Avatar } from "@/shared/ui/Avatar";
import type { EchoView } from "../model/types";
import { EchoCardBody } from "./EchoCardBody";
import { EchoDetailLink } from "./EchoDetailLink";

/** The peer an Echo arrived from, as the hub presents it. */
export interface PeerView {
  name: string;
  host: string;
  /** Empty means the peer has no logo; render its name initial instead. */
  logoURL: string;
  /** The peer's public page on this instance. */
  href: string;
  /** The remote URL this Echo lives at, if the peer exposes one. */
  remoteUrl: string;
}

export interface EchoCompactCardProps {
  echo: EchoView;
  peer: PeerView;
  className?: string;
}

/**
 * An Echo that arrived from a subscribed peer.
 *
 * It reads as a card rather than a row: the peer is named first, the body is
 * clipped, and the whole thing leads out to the source instead of a local
 * thread, which this instance does not own.
 */
export function EchoCompactCard({ echo, peer, className }: EchoCompactCardProps) {
  const { t, i18n } = useTranslation();
  const time = echo.publishedTime || echo.createTime;

  return (
    <article
      className={cn(
        "flex flex-col gap-md border-b border-line px-lg py-lg transition-colors hover:bg-soft/60",
        className,
      )}
    >
      <header className="flex items-center gap-xs">
        {peer.logoURL ? (
          <img
            src={peer.logoURL}
            alt=""
            className="size-5 shrink-0 rounded-pill object-cover"
            loading="lazy"
            decoding="async"
          />
        ) : (
          <span
            aria-hidden="true"
            className="grid size-5 shrink-0 place-items-center rounded-pill border border-line font-display text-micro font-bold text-ink-2"
          >
            {peer.name.slice(0, 1).toUpperCase()}
          </span>
        )}
        <a
          href={peer.href}
          target="_blank"
          rel="noreferrer"
          className="truncate text-micro font-medium text-ink-2 hover:text-ink hover:underline"
        >
          {peer.name}
        </a>
        <span className="truncate text-micro text-muted">@{peer.host}</span>
        <time
          dateTime={time}
          title={formatDateTime(time, i18n.language)}
          className="ms-auto shrink-0 text-micro text-muted"
        >
          {formatRelativeTime(time, i18n.language)}
        </time>
      </header>

      <div className="flex items-start gap-sm">
        <Avatar
          name={echo.author.displayName}
          src={echo.author.avatarUrl || undefined}
          className="size-8 shrink-0"
        />
        <div className="min-w-0 flex-1">
          <EchoDetailLink
            echo={echo}
            className="truncate text-compact font-medium text-ink hover:underline"
          >
            {echo.author.displayName}
          </EchoDetailLink>
          <EchoCardBody echo={echo} clamp className="mt-2xs" />
        </div>
      </div>

      <div className="flex items-center justify-between gap-sm">
        <span className="min-w-0 truncate text-micro text-muted">
          {t("echoCard.hub.via", { host: peer.host })}
        </span>
        <a
          href={peer.remoteUrl || peer.href}
          target="_blank"
          rel="noreferrer"
          aria-label={t("echoCard.hub.open", { host: peer.host })}
          className="inline-flex shrink-0 items-center gap-1 text-micro text-muted transition-colors hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
        >
          {t("echoCard.hub.source")}
          <ArrowUpRight size={12} aria-hidden="true" />
        </a>
      </div>
    </article>
  );
}
