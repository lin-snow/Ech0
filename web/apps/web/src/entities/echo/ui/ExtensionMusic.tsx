import { Loader2, Music2, Pause, Play } from "lucide-react";
import type { ChangeEvent, ReactNode } from "react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { usePublicSettings } from "@/api/queries";
import { claimMediaFocus } from "@/lib/mediaFocus";
import {
  parseMusicUrl,
  useMusicTrack,
  type MusicProvider,
  type MusicTrack,
  type ParsedMusicUrl,
} from "@/lib/music";
import { EmbedFrame } from "./extension/EmbedFrame";
import { ExtensionHeaderLink, ExtensionShell } from "./extension/ExtensionShell";
import { hostLabel, httpUrl } from "./extension/urls";

const PROVIDER_KEYS = {
  netease: "echoCard.extension.providers.netease",
  tencent: "echoCard.extension.providers.tencent",
  apple: "echoCard.extension.providers.apple",
} as const satisfies Record<MusicProvider, string>;

const TYPE_KEYS = {
  song: "echoCard.extension.mediaTypes.song",
  playlist: "echoCard.extension.mediaTypes.playlist",
  album: "echoCard.extension.mediaTypes.album",
} as const satisfies Record<ParsedMusicUrl["type"], string>;

export function MusicExtension({ url }: { url: string }) {
  const { t } = useTranslation();
  const parsed = parseMusicUrl(url);
  const href = httpUrl(url);

  if (!parsed) {
    const host = href ? hostLabel(href) : "";
    return (
      <ExtensionShell icon={<Music2 />} label={t("echoCard.extension.music")} href={href}>
        <div className="flex items-center gap-md">
          <span
            aria-hidden="true"
            className="flex size-12 shrink-0 items-center justify-center border border-line bg-soft text-muted"
          >
            <Music2 className="size-5" />
          </span>
          <span className="truncate text-compact font-medium text-ink">
            {host || t("echoCard.extension.unavailable")}
          </span>
        </div>
      </ExtensionShell>
    );
  }

  const provider = t(PROVIDER_KEYS[parsed.server]);
  const typeLabel = t(TYPE_KEYS[parsed.type]);
  const label = `${provider} · ${typeLabel}`;
  const action = href ? (
    <ExtensionHeaderLink
      href={href}
      label={t("echoCard.extension.openOnProvider", { provider })}
    />
  ) : undefined;

  if (parsed.server === "apple") {
    return (
      <AppleMusicCard
        info={parsed}
        provider={provider}
        typeLabel={typeLabel}
        label={label}
        action={action}
      />
    );
  }

  return (
    <MetingMusicCard
      info={parsed}
      provider={provider}
      typeLabel={typeLabel}
      label={label}
      action={action}
      href={href}
    />
  );
}

interface MusicCardChrome {
  provider: string;
  typeLabel: string;
  label: string;
  action?: ReactNode;
}

function MetingMusicCard({
  info,
  provider,
  typeLabel,
  label,
  action,
  href,
}: MusicCardChrome & { info: ParsedMusicUrl; href: string | null }) {
  const settings = usePublicSettings();

  const metingApi = settings.data?.metingApi?.trim() ?? "";
  const track = useMusicTrack(metingApi, info);
  const loading = settings.isLoading || (Boolean(metingApi) && track.isLoading);

  if (loading) {
    return (
      <ExtensionShell icon={<Music2 />} label={label} action={action}>
        <MusicSkeleton />
      </ExtensionShell>
    );
  }

  if (!metingApi || !track.data) {
    return <MusicFallback provider={provider} typeLabel={typeLabel} label={label} href={href} />;
  }

  return (
    <ExtensionShell icon={<Music2 />} label={label} action={action}>
      <MetingPlayer key={track.data.url} track={track.data} />
    </ExtensionShell>
  );
}

function MusicFallback({
  provider,
  typeLabel,
  label,
  href,
}: {
  provider: string;
  typeLabel: string;
  label: string;
  href: string | null;
}) {
  const { t } = useTranslation();
  const title = href
    ? t("echoCard.extension.openOnProvider", { provider })
    : t("echoCard.extension.unavailable");

  return (
    <ExtensionShell icon={<Music2 />} label={label} href={href}>
      <div className="flex items-center gap-md">
        <span
          aria-hidden="true"
          className="flex size-12 shrink-0 items-center justify-center border border-line bg-soft text-muted"
        >
          <Music2 className="size-5" />
        </span>
        <span className="flex min-w-0 flex-1 flex-col gap-2xs">
          <span className="truncate text-compact font-medium text-ink">{title}</span>
          <span className="truncate font-mono text-meta text-muted">
            {href ? `${typeLabel} · ${hostLabel(href)}` : typeLabel}
          </span>
        </span>
      </div>
    </ExtensionShell>
  );
}

function MusicSkeleton() {
  const { t } = useTranslation();

  return (
    <div className="flex flex-col gap-sm" role="status">
      <div className="flex items-center gap-md">
        <span aria-hidden="true" className="size-12 shrink-0 bg-soft" />
        <span aria-hidden="true" className="flex min-w-0 flex-1 flex-col gap-xs">
          <span className="block h-3 w-2/3 bg-soft" />
          <span className="block h-2.5 w-1/2 bg-soft" />
        </span>
      </div>
      <div className="flex items-center gap-sm" aria-hidden="true">
        <span className="block h-2.5 w-10 shrink-0 bg-soft" />
        <span className="block h-1.5 min-w-0 flex-1 bg-soft" />
        <span className="block h-2.5 w-10 shrink-0 bg-soft" />
      </div>
      <span className="sr-only">{t("echoCard.extension.loading")}</span>
    </div>
  );
}

function MetingPlayer({ track }: { track: MusicTrack }) {
  const { t } = useTranslation();
  const audioRef = useRef<HTMLAudioElement>(null);
  const [playing, setPlaying] = useState(false);
  const [buffering, setBuffering] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  const [duration, setDuration] = useState(0);
  const [failed, setFailed] = useState(false);
  const [coverFailed, setCoverFailed] = useState(false);

  useEffect(() => {
    const audio = audioRef.current;
    return () => {
      if (audio && !audio.paused) audio.pause();
    };
  }, []);

  const syncDuration = (audio: HTMLAudioElement) => {
    setDuration(Number.isFinite(audio.duration) && audio.duration > 0 ? audio.duration : 0);
  };

  const toggle = () => {
    const audio = audioRef.current;
    if (!audio || failed) return;
    if (audio.paused) {
      void audio.play().catch((error: unknown) => {
        if (
          error instanceof DOMException &&
          (error.name === "AbortError" || error.name === "NotAllowedError")
        ) {
          setPlaying(false);
          setBuffering(false);
          return;
        }
        setPlaying(false);
        setBuffering(false);
        setFailed(true);
      });
      return;
    }
    audio.pause();
  };

  const seek = (event: ChangeEvent<HTMLInputElement>) => {
    const audio = audioRef.current;
    const next = Number(event.currentTarget.value);
    if (!audio || !Number.isFinite(next)) return;
    const clamped = duration > 0 ? Math.min(Math.max(next, 0), duration) : Math.max(next, 0);
    audio.currentTime = clamped;
    setElapsed(clamped);
  };

  const title = track.name || t("echoCard.extension.trackUnknown");
  const artist = track.artist || t("echoCard.extension.artistUnknown");

  if (failed) {
    return (
      <div className="flex items-center gap-md">
        <span
          aria-hidden="true"
          className="flex size-12 shrink-0 items-center justify-center border border-line bg-soft text-muted"
        >
          <Music2 className="size-5" />
        </span>
        <span className="flex min-w-0 flex-1 flex-col gap-2xs">
          <span className="truncate text-compact font-medium text-ink" dir="auto">
            {title}
          </span>
          <span className="truncate text-meta text-muted">{t("echoCard.extension.musicUnavailable")}</span>
        </span>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-sm">
      <div className="flex items-center gap-md">
        <span
          aria-hidden="true"
          className="size-12 shrink-0 overflow-hidden border border-line bg-soft"
        >
          {track.cover && !coverFailed ? (
            <img
              src={track.cover}
              alt=""
              loading="lazy"
              decoding="async"
              referrerPolicy="no-referrer"
              onError={() => setCoverFailed(true)}
              className="size-full object-cover"
            />
          ) : (
            <span className="grid size-full place-items-center text-muted">
              <Music2 className="size-5" />
            </span>
          )}
        </span>
        <span className="flex min-w-0 flex-1 flex-col gap-2xs">
          <span className="truncate text-compact font-medium text-ink" dir="auto" title={title}>
            {title}
          </span>
          <span className="truncate text-meta text-muted" dir="auto" title={artist}>
            {artist}
          </span>
        </span>
        <button
          type="button"
          onClick={toggle}
          aria-label={
            playing ? t("echoCard.extension.pauseMusic") : t("echoCard.extension.playMusic")
          }
          className="flex size-10 shrink-0 items-center justify-center rounded-control border border-line bg-surface text-ink transition-colors hover:bg-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
        >
          {buffering && playing ? (
            <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" />
          ) : playing ? (
            <Pause className="size-4 fill-current" aria-hidden="true" />
          ) : (
            <Play className="ms-0.5 size-4 fill-current" aria-hidden="true" />
          )}
        </button>
      </div>
      <div className="flex items-center gap-sm">
        <span
          aria-hidden="true"
          className="w-10 shrink-0 font-mono text-micro tabular-nums text-muted"
        >
          {formatClock(elapsed)}
        </span>
        <input
          type="range"
          min={0}
          max={duration}
          step={0.1}
          value={Math.min(elapsed, duration)}
          disabled={duration <= 0}
          onChange={seek}
          aria-label={t("echoCard.extension.musicProgress")}
          className="min-w-0 flex-1 cursor-pointer accent-ink disabled:cursor-default"
        />
        <span
          aria-hidden="true"
          className="w-10 shrink-0 text-end font-mono text-micro tabular-nums text-muted"
        >
          {formatClock(duration)}
        </span>
      </div>
      <audio
        ref={audioRef}
        src={track.url}
        preload="metadata"
        className="hidden"
        onPlay={(event) => {
          setPlaying(true);
          setBuffering(false);
          claimMediaFocus(event.currentTarget);
        }}
        onPlaying={() => setBuffering(false)}
        onWaiting={(event) => {
          if (!event.currentTarget.paused) setBuffering(true);
        }}
        onCanPlay={() => setBuffering(false)}
        onPause={() => {
          setPlaying(false);
          setBuffering(false);
        }}
        onEnded={(event) => {
          event.currentTarget.currentTime = 0;
          setPlaying(false);
          setBuffering(false);
          setElapsed(0);
        }}
        onLoadedMetadata={(event) => syncDuration(event.currentTarget)}
        onDurationChange={(event) => syncDuration(event.currentTarget)}
        onTimeUpdate={(event) => setElapsed(event.currentTarget.currentTime)}
        onSeeked={(event) => setElapsed(event.currentTarget.currentTime)}
        onError={() => {
          setPlaying(false);
          setBuffering(false);
          setFailed(true);
        }}
      />
    </div>
  );
}

function AppleMusicCard({
  info,
  provider,
  typeLabel,
  label,
  action,
}: MusicCardChrome & { info: ParsedMusicUrl }) {
  const { t } = useTranslation();
  const [activeId, setActiveId] = useState<string | null>(null);
  const active = activeId === info.id;

  return (
    <ExtensionShell icon={<Music2 />} label={label} action={action} bodyClassName="p-0">
      {active ? (
        <EmbedFrame
          key={info.id}
          src={`https://embed.music.apple.com/cn/${info.type}/${encodeURIComponent(info.id)}`}
          title={t("echoCard.extension.musicPlayer", { provider })}
          className="h-44"
          allow="autoplay *; encrypted-media *; fullscreen *; clipboard-write"
          allowFullScreen
          sandbox="allow-forms allow-popups allow-same-origin allow-scripts allow-storage-access-by-user-activation allow-top-navigation-by-user-activation"
        />
      ) : (
        <button
          type="button"
          onClick={() => setActiveId(info.id)}
          className="flex w-full items-center gap-md p-md text-left transition-colors hover:bg-soft/40 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ink"
        >
          <span
            aria-hidden="true"
            className="flex size-12 shrink-0 items-center justify-center border border-line bg-soft text-muted"
          >
            <Music2 className="size-5" />
          </span>
          <span className="flex min-w-0 flex-1 flex-col gap-2xs">
            <span className="truncate text-compact font-medium text-ink">{typeLabel}</span>
            <span className="truncate text-meta text-muted">
              {t("echoCard.extension.loadPlayer", { provider })}
            </span>
          </span>
          <span
            aria-hidden="true"
            className="flex size-10 shrink-0 items-center justify-center rounded-control border border-line bg-surface text-ink"
          >
            <Play className="ms-0.5 size-4 fill-current" />
          </span>
        </button>
      )}
    </ExtensionShell>
  );
}

function formatClock(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return "0:00";
  const total = Math.floor(seconds);
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const rest = total % 60;
  if (hours > 0) {
    return `${hours}:${String(minutes).padStart(2, "0")}:${String(rest).padStart(2, "0")}`;
  }
  return `${minutes}:${String(rest).padStart(2, "0")}`;
}
