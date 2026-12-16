import { Play, Video } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { EmbedFrame } from "./extension/EmbedFrame";
import { ExtensionHeaderLink, ExtensionShell } from "./extension/ExtensionShell";

const BILIBILI_ID = /^BV[0-9A-Za-z]{10}$/;

export function VideoExtension({ videoId }: { videoId: string }) {
  const { t } = useTranslation();
  const id = videoId.trim();
  const isBilibili = BILIBILI_ID.test(id);
  const [playingId, setPlayingId] = useState<string | null>(null);
  const [failedThumbId, setFailedThumbId] = useState<string | null>(null);

  if (!id) {
    return (
      <ExtensionShell icon={<Video />} label={t("echoCard.extension.video")}>
        <p className="text-meta text-muted">{t("echoCard.extension.unavailable")}</p>
      </ExtensionShell>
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

  return (
    <ExtensionShell
      icon={<Video />}
      label={provider}
      action={
        <ExtensionHeaderLink
          href={watchUrl}
          label={t("echoCard.extension.watchOn", { provider })}
        />
      }
      bodyClassName="p-0"
    >
      {playing ? (
        <EmbedFrame
          key={id}
          src={embedUrl}
          title={t("echoCard.extension.videoPlayer", { provider })}
          className="aspect-video"
          allow="autoplay; encrypted-media; fullscreen; picture-in-picture"
          allowFullScreen
        />
      ) : (
        <button
          type="button"
          onClick={() => setPlayingId(id)}
          aria-label={t("echoCard.extension.playVideo", { provider })}
          className="group/facade relative block aspect-video w-full overflow-hidden bg-soft focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ink"
        >
          {showThumb ? (
            <img
              src={`https://i.ytimg.com/vi/${encodeURIComponent(id)}/hqdefault.jpg`}
              alt=""
              loading="lazy"
              decoding="async"
              referrerPolicy="no-referrer"
              onError={() => setFailedThumbId(id)}
              className="size-full object-cover"
            />
          ) : (
            <span
              aria-hidden="true"
              className="flex size-full items-center justify-center bg-soft text-muted"
            >
              <Video className="size-10 opacity-40" />
            </span>
          )}
          <span aria-hidden="true" className="absolute inset-0 grid place-items-center">
            <span className="flex size-12 items-center justify-center rounded-control border border-line bg-surface/90 text-ink backdrop-blur-sm transition-colors group-hover/facade:border-line-strong group-hover/facade:bg-surface">
              <Play className="ms-0.5 size-5 fill-current" />
            </span>
          </span>
          <span
            aria-hidden="true"
            className="absolute inset-x-0 bottom-0 flex items-end justify-between gap-sm p-sm"
          >
            <span className="inline-flex items-center gap-1 border border-line bg-surface/90 px-sm py-2xs text-micro font-medium text-ink">
              {provider}
            </span>
            <span className="max-w-[55%] truncate border border-line bg-surface/90 px-sm py-2xs font-mono text-micro text-ink-2">
              {id}
            </span>
          </span>
        </button>
      )}
    </ExtensionShell>
  );
}
