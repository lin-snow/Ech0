import { Loader2, Pause, Play } from "lucide-react";
import { useRef, useState } from "react";
import type { CSSProperties } from "react";
import { useTranslation } from "react-i18next";
import { claimMediaFocus } from "@/lib/mediaFocus";
import {
  durationSecondsFromMs,
  formatMediaTime,
  mediaDurationSeconds,
} from "@/lib/mediaPlayback";
import type { EchoMediaFile } from "../model/types";

export interface EchoAudioPlayerProps {
  file: EchoMediaFile;
}

/** Builds a short format label such as `M4A` from the file name or MIME type. */
function audioFormatLabel(file: EchoMediaFile): string {
  const dot = file.name.lastIndexOf(".");
  if (dot > 0 && dot < file.name.length - 1) return file.name.slice(dot + 1).toUpperCase();
  const subtype = file.mimeType.split("/")[1]?.split(";")[0]?.trim();
  return subtype ? subtype.toUpperCase() : "";
}

export function EchoAudioPlayer({ file }: EchoAudioPlayerProps) {
  const { t } = useTranslation();
  const audioRef = useRef<HTMLAudioElement>(null);
  const [playing, setPlaying] = useState(false);
  const [buffering, setBuffering] = useState(false);
  const [failed, setFailed] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  const [duration, setDuration] = useState(() => durationSecondsFromMs(file.durationMs));
  const format = audioFormatLabel(file);
  const progress = duration > 0 ? Math.min(100, Math.max(0, (elapsed / duration) * 100)) : 0;
  const value = duration > 0 ? Math.min(elapsed, duration) : 0;
  const max = duration > 0 ? duration : 1;

  const togglePlay = () => {
    const audio = audioRef.current;
    if (!audio || failed) return;
    if (!audio.paused) {
      audio.pause();
      return;
    }
    const atEnd = audio.ended || (duration > 0 && audio.currentTime >= duration);
    if (atEnd) {
      audio.currentTime = 0;
      setElapsed(0);
    }
    setBuffering(true);
    void audio.play().catch(() => {
      setBuffering(false);
      setPlaying(false);
    });
  };

  const seek = (next: number) => {
    const audio = audioRef.current;
    if (!audio || audio.readyState < 1 || !Number.isFinite(next)) return;
    const target = Math.max(0, Math.min(next, duration > 0 ? duration : next));
    audio.currentTime = target;
    setElapsed(target);
  };

  return (
    <figure className="flex w-full min-w-0 flex-col gap-sm rounded-media border border-line bg-surface p-md">
      <audio
        ref={audioRef}
        src={file.src}
        preload="metadata"
        className="hidden"
        onPlay={(event) => {
          setPlaying(true);
          setBuffering(false);
          claimMediaFocus(event.currentTarget);
        }}
        onPlaying={() => {
          setPlaying(true);
          setBuffering(false);
        }}
        onPause={() => {
          setPlaying(false);
          setBuffering(false);
        }}
        onWaiting={(event) => setBuffering(!event.currentTarget.paused)}
        onCanPlay={() => setBuffering(false)}
        onLoadedMetadata={(event) =>
          setDuration(mediaDurationSeconds(event.currentTarget, file.durationMs))
        }
        onDurationChange={(event) =>
          setDuration(mediaDurationSeconds(event.currentTarget, file.durationMs))
        }
        onTimeUpdate={(event) => setElapsed(event.currentTarget.currentTime)}
        onSeeked={(event) => setElapsed(event.currentTarget.currentTime)}
        onEnded={(event) => {
          setPlaying(false);
          setBuffering(false);
          const endedAt = mediaDurationSeconds(event.currentTarget, file.durationMs);
          if (endedAt > 0) setElapsed(endedAt);
        }}
        onError={() => {
          setFailed(true);
          setPlaying(false);
          setBuffering(false);
        }}
      />

      <div className="flex min-w-0 items-center gap-md">
        <button
          type="button"
          onClick={togglePlay}
          disabled={failed}
          aria-label={
            playing ? t("echoCard.pauseAudio") : t("echoCard.playAudio")
          }
          className="flex size-10 shrink-0 cursor-pointer items-center justify-center rounded-pill bg-ink text-page transition duration-150 ease-standard hover:opacity-80 active:scale-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink disabled:cursor-not-allowed disabled:opacity-40 motion-reduce:transition-none motion-reduce:active:scale-100"
        >
          {buffering ? (
            <Loader2 size={16} className="animate-spin motion-reduce:animate-none" aria-hidden="true" />
          ) : playing ? (
            <Pause size={16} className="fill-current" aria-hidden="true" />
          ) : (
            <Play size={16} className="ms-0.5 fill-current" aria-hidden="true" />
          )}
        </button>

        <div className="min-w-0 flex-1">
          <p className="truncate text-compact font-medium text-ink" title={file.name}>
            {file.name}
          </p>
          <p className="mt-2xs truncate text-micro uppercase tracking-meta text-muted">
            {failed
              ? t("echoCard.audioUnavailable")
              : [t("echoCard.audio"), format].filter(Boolean).join(" · ")}
          </p>
        </div>
      </div>

      <div className="flex min-w-0 items-center gap-sm">
        <span
          className="w-12 shrink-0 text-end font-mono text-micro tabular-nums text-muted"
          aria-hidden="true"
        >
          {formatMediaTime(elapsed)}
        </span>
        <input
          type="range"
          min={0}
          max={max}
          step="any"
          value={value}
          disabled={failed || duration <= 0}
          onChange={(event) => seek(Number(event.currentTarget.value))}
          aria-label={t("echoCard.seekAudio")}
          aria-valuetext={`${formatMediaTime(elapsed)} / ${formatMediaTime(duration)}`}
          className="echo-scrubber min-w-0 flex-1"
          style={{ "--scrub-progress": `${progress}%` } as CSSProperties}
        />
        <span
          className="w-12 shrink-0 font-mono text-micro tabular-nums text-muted"
          aria-hidden="true"
        >
          {duration > 0 ? formatMediaTime(duration) : "--:--"}
        </span>
      </div>
    </figure>
  );
}
