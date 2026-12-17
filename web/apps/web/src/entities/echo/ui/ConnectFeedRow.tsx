import { cn } from "@ech0/ui/cn";
import { useTranslation } from "react-i18next";
import { EchoBirdSmall } from "@/components/ui/Brand";
import { formatDateTime, formatRelativeTime } from "@/lib/date";
import { Avatar } from "@/shared/ui/Avatar";
import type { EchoView } from "../model/types";
import { EchoCardBody } from "./EchoCardBody";

/** The Connect peer a remote Echo arrived from. */
export interface ConnectPeerView {
  name: string;
  host: string;
  /** The instance logo shown in the timeline avatar slot, when the peer has one. */
  logoUrl: string;
  /** The peer's public page on its own instance. */
  href: string;
  /** The remote URL this Echo lives at, if the peer exposes one. */
  remoteUrl: string;
}

export interface ConnectFeedRowProps {
  echo: EchoView;
  peer: ConnectPeerView;
  /** Above-the-fold rows load their media eagerly; the rest stay lazy. */
  priority?: boolean;
  className?: string;
}

/**
 * One Echo from the Circle, laid out on the same timeline rhythm as
 * `EchoFeedRow`: avatar, author line, and body.
 *
 * This instance does not own the remote Echo, so the row itself is not a
 * link; only the bird in the top-right corner opens the original post.
 */
export function ConnectFeedRow({ echo, peer, priority = false, className }: ConnectFeedRowProps) {
  const { t, i18n } = useTranslation();
  const time = echo.publishedTime || echo.createTime;
  const sourceUrl = peer.remoteUrl || peer.href;
  const peerLabel = peer.name || peer.host;
  const peerLogo = peer.logoUrl.trim();
  const peerInitial = (peerLabel.slice(0, 1) || "?").toUpperCase();

  return (
    <article
      className={cn(
        "relative px-lg pt-3.5 pb-md",
        "before:pointer-events-none before:absolute before:inset-x-[0.5px] before:bottom-0 before:h-px",
        "before:shadow-[inset_0_-0.5px_0_0_var(--border-divider)] before:content-['']",
        className,
      )}
    >
      <div className="flex items-start gap-md">
        <div className="flex w-avatar-column shrink-0 justify-center">
          <Avatar
            name={peerLabel}
            src={peerLogo || undefined}
            fallback={
              <span className="font-display text-feed font-semibold text-ink-2">{peerInitial}</span>
            }
            className="size-avatar"
          />
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-2xs pe-2.5">
          <header className="flex h-[27px] items-center gap-[5px]">
            <div className="flex min-w-0 flex-1 items-center gap-[5px]">
              <span
                title={peer.host}
                className="truncate text-feed leading-[27px] font-semibold text-ink"
              >
                {peerLabel}
              </span>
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
                    {formatRelativeTime(time, i18n.language)}
                  </time>
                </>
              ) : null}
            </div>
            <a
              href={sourceUrl}
              target="_blank"
              rel="noreferrer"
              aria-label={t("echoCard.hub.open")}
              title={t("echoCard.hub.open")}
              className="grid size-7 shrink-0 place-items-center rounded-pill text-ink-2 transition-colors hover:bg-soft hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
            >
              <EchoBirdSmall size={18} />
            </a>
          </header>

          <EchoCardBody echo={echo} density="feed" clamp priority={priority} linkTitle={false} />
        </div>
      </div>
    </article>
  );
}
