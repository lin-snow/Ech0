import { Play, Video } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@ech0/ui/cn";
import { EmbedFrame } from "./extension/EmbedFrame";
import {
  ExtensionLinkCard,
  ExtensionOpenLink,
  ExtensionRow,
  ExtensionShell,
  extensionRowClass,
  extensionRowInteractiveClass,
} from "./extension/ExtensionShell";

const BILIBILI_ID = /^BV[0-9A-Za-z]{10}$/;

export function VideoExtension({ videoId }: { videoId: string }) {
  const { t } = useTranslation();
  const id = videoId.trim();
  const isBilibili = BILIBILI_ID.test(id);
  const [playingId, setPlayingId] = useState<string | null>(null);
  const [failedThumbId, setFailedThumbId] = useState<string | null>(null);

  if (!id) {
    return (
      <ExtensionLinkCard href={null}>
        <ExtensionRow
          icon={<Video />}
          title={t("echoCard.extension.video")}
          meta={t("echoCard.extension.unavailable")}
        />
      </ExtensionLinkCard>
    );
  }

  const provider = isBilibili
    ? t("echoCard.extension.providers.bilibili")
    : t("echoCard.extension.providers.youtube");
  const watchUrl = isBilibili
    ? `https://www.bilibili.com/video/${encodeURIComponent(id)}`
    : `https://www.youtube.com/watch?v=${encodeURIComponent(id)}`;
  const embedUrl = isBilibili
    ? `https://www.bilibili.com/blackboard/html5mobileplayer.html?bvid=${encodeURIComponent(id)}&as_wide=1&high_quality=1&danmaku=0`
    : `https://www.youtube-nocookie.com/embed/${encodeURIComponent(id)}?autoplay=1&rel=0`;
  const showThumb = !isBilibili && failedThumbId !== id;
  const playing = playingId === id;
  const openLabel = t("echoCard.extension.watchOn", { provider });

  const footer = (
    <div className="flex items-center gap-sm border-t border-line ps-md pe-1 py-2xs text-micro text-muted">
      <span className="shrink-0 font-medium text-ink-2">{provider}</span>
      <span aria-hidden="true">·</span>
      <span className="min-w-0 truncate font-mono">{id}</span>
      <ExtensionOpenLink href={watchUrl} label={openLabel} className="ms-auto" />
    </div>
  );

  if (playing) {
    return (
      <ExtensionShell>
        <EmbedFrame
          key={id}
          src={embedUrl}
          title={t("echoCard.extension.videoPlayer", { provider })}
          className="aspect-video"
          allow="autoplay; encrypted-media; fullscreen; picture-in-picture"
          allowFullScreen
        />
        {footer}
      </ExtensionShell>
    );
  }

  if (showThumb) {
    return (
      <ExtensionShell>
        <button
          type="button"
          onClick={() => setPlayingId(id)}
          aria-label={t("echoCard.extension.playVideo", { provider })}
          className="group/facade relative block aspect-video w-full overflow-hidden bg-soft focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ink"
        >
          <img
            src={`https://i.ytimg.com/vi/${encodeURIComponent(id)}/hqdefault.jpg`}
            alt=""
            loading="lazy"
            decoding="async"
            referrerPolicy="no-referrer"
            onError={() => setFailedThumbId(id)}
            className="size-full object-cover"
          />
          <span aria-hidden="true" className="absolute inset-0 grid place-items-center">
            <span className="flex size-11 items-center justify-center border border-line bg-surface/90 text-ink backdrop-blur-sm transition-colors group-hover/facade:border-ink">
              <Play className="ms-0.5 size-4 fill-current" />
            </span>
          </span>
        </button>
        {footer}
      </ExtensionShell>
    );
  }

  return (
    <ExtensionShell>
      <div className="flex items-center">
        <button
          type="button"
          onClick={() => setPlayingId(id)}
          aria-label={t("echoCard.extension.playVideo", { provider })}
          className={cn("group flex-1", extensionRowClass, extensionRowInteractiveClass)}
        >
          <ExtensionRow
            icon={<Video />}
            title={provider}
            meta={id}
            mono
            trailing={
              <span
                aria-hidden="true"
                className="flex size-8 items-center justify-center border border-line bg-surface text-ink transition-colors group-hover:border-line-strong"
              >
                <Play className="ms-0.5 size-3.5 fill-current" />
              </span>
            }
          />
        </button>
        <ExtensionOpenLink href={watchUrl} label={openLabel} className="me-1" />
      </div>
    </ExtensionShell>
  );
}
