import { Loader2, Maximize2, Pause, Play, Volume2, VolumeX } from "lucide-react";
import { useRef, useState } from "react";
import type { CSSProperties, MouseEvent } from "react";
import { useTranslation } from "react-i18next";
import { claimMediaFocus } from "@/lib/mediaFocus";
import {
  durationSecondsFromMs,
  formatMediaTime,
  mediaDurationSeconds,
} from "@/lib/mediaPlayback";
import type { EchoMediaFile, EchoVideoPlayback } from "../model/types";

export interface EchoVideoPlayerProps {
  file: EchoMediaFile;
  variant?: "card" | "viewer";
  initialTime?: number;
  autoPlay?: boolean;
  onOpenViewer?: (playback: EchoVideoPlayback) => void;
}

/** Uses measured dimensions when available; fall back to a standard widescreen frame. */
function initialVideoAspect(file: EchoMediaFile): number {
  return file.width && file.height && file.width > 0 && file.height > 0
    ? file.width / file.height
    : 16 / 9;
}

export function EchoVideoPlayer({
  file,
  variant = "card",
  initialTime = 0,
  autoPlay = false,
  onOpenViewer,
}: EchoVideoPlayerProps) {
  const { t } = useTranslation();
  const videoRef = useRef<HTMLVideoElement>(null);
  const pendingStartRef = useRef({ time: initialTime, play: autoPlay });
  const [aspect, setAspect] = useState(() => initialVideoAspect(file));
  const [playing, setPlaying] = useState(false);
  const [buffering, setBuffering] = useState(false);
  const [failed, setFailed] = useState(false);
  const [muted, setMuted] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  const [duration, setDuration] = useState(() => durationSecondsFromMs(file.durationMs));
  const progress = duration > 0 ? Math.min(100, Math.max(0, (elapsed / duration) * 100)) : 0;
  const value = duration > 0 ? Math.min(elapsed, duration) : 0;
  const max = duration > 0 ? duration : 1;
  const isViewer = variant === "viewer";

  const applyPendingStart = (video: HTMLVideoElement) => {
    const pending = pendingStartRef.current;
    if (!pending.play && pending.time <= 0) return;
    pendingStartRef.current = { time: 0, play: false };
    const measured = mediaDurationSeconds(video, file.durationMs);
    const pendingTime = Number.isFinite(pending.time) ? Math.max(pending.time, 0) : 0;
    const time = measured > 0 ? Math.min(pendingTime, measured) : pendingTime;
    if (time > 0) {
      video.currentTime = time;
      setElapsed(time);
    }
    if (pending.play) {
      setBuffering(true);
      void video.play().catch(() => {
        setBuffering(false);
        setPlaying(false);
      });
    }
  };

  const togglePlay = () => {
    const video = videoRef.current;
    if (!video || failed) return;
    if (!video.paused) {
      video.pause();
      return;
    }
    const atEnd = video.ended || (duration > 0 && video.currentTime >= duration);
    if (atEnd) {
      video.currentTime = 0;
      setElapsed(0);
    }
    setBuffering(true);
    void video.play().catch(() => {
      setBuffering(false);
      setPlaying(false);
    });
  };

  const toggleMute = () => {
    const video = videoRef.current;
    if (!video || failed) return;
    video.muted = !video.muted;
    setMuted(video.muted);
  };

  const openViewer = (event: MouseEvent<HTMLButtonElement>) => {
    event.stopPropagation();
    if (!onOpenViewer) return;
    const video = videoRef.current;
    const state: EchoVideoPlayback = {
      currentTime: video?.currentTime ?? elapsed,
      playing: Boolean(video && !video.paused && !video.ended),
    };
    if (state.playing) video?.pause();
    onOpenViewer(state);
  };

  return (
    <figure className={`echo-video${isViewer ? " echo-video--viewer" : ""}`}>
      <div
        className="echo-video__frame"
        style={{ "--echo-video-aspect": aspect } as CSSProperties}
      >
        <video
          ref={videoRef}
          src={file.src}
          preload="metadata"
          playsInline
          aria-label={file.name}
          className="echo-video__media"
          onClick={(event) => {
            event.stopPropagation();
            togglePlay();
          }}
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
          onLoadedMetadata={(event) => {
            const video = event.currentTarget;
            setDuration(mediaDurationSeconds(video, file.durationMs));
            if (video.videoWidth > 0 && video.videoHeight > 0) {
              setAspect(video.videoWidth / video.videoHeight);
            }
            applyPendingStart(video);
          }}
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
          onVolumeChange={(event) => setMuted(event.currentTarget.muted)}
          onError={() => {
            setFailed(true);
            setPlaying(false);
            setBuffering(false);
          }}
        />

        {failed ? (
          <div className="echo-video__error" role="status">
            {t("echoCard.videoUnavailable")}
          </div>
        ) : (
          <>
            {buffering || !playing ? (
              <span className="echo-video__center" aria-hidden="true">
                {buffering ? (
                  <Loader2
                    size={22}
                    className="animate-spin text-overlay-ink motion-reduce:animate-none"
                  />
                ) : (
                  <span className="echo-video__play">
                    <Play size={18} className="fill-current" />
                  </span>
                )}
              </span>
            ) : null}

            <div
              className="echo-video__controls"
              onClick={(event) => event.stopPropagation()}
            >
              <button
                type="button"
                className="echo-video__control"
                onClick={togglePlay}
                aria-label={playing ? t("echoCard.pauseVideo") : t("echoCard.playVideo")}
              >
                {playing ? (
                  <Pause size={14} className="fill-current" aria-hidden="true" />
                ) : (
                  <Play size={14} className="ms-2xs fill-current" aria-hidden="true" />
                )}
              </button>
              <span
                className="echo-video__time echo-video__time--current"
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
                disabled={duration <= 0}
                onChange={(event) => {
                  const next = Number(event.currentTarget.value);
                  const video = videoRef.current;
                  if (!video || video.readyState < 1 || !Number.isFinite(next)) return;
                  const target = Math.max(0, Math.min(next, duration > 0 ? duration : next));
                  video.currentTime = target;
                  setElapsed(target);
                }}
                aria-label={t("echoCard.seekVideo")}
                aria-valuetext={`${formatMediaTime(elapsed)} / ${formatMediaTime(duration)}`}
                className="echo-scrubber echo-scrubber--video min-w-0 flex-1"
                style={{ "--scrub-progress": `${progress}%` } as CSSProperties}
              />
              <span className="echo-video__time" aria-hidden="true">
                {duration > 0 ? formatMediaTime(duration) : "--:--"}
              </span>
              <button
                type="button"
                className="echo-video__control"
                onClick={toggleMute}
                aria-label={muted ? t("echoCard.unmuteVideo") : t("echoCard.muteVideo")}
                aria-pressed={muted}
              >
                {muted ? (
                  <VolumeX size={16} aria-hidden="true" />
                ) : (
                  <Volume2 size={16} aria-hidden="true" />
                )}
              </button>
              {onOpenViewer ? (
                <button
                  type="button"
                  className="echo-video__control echo-video__control--expand"
                  onClick={openViewer}
                  aria-label={t("echoCard.openVideo")}
                >
                  <Maximize2 size={15} aria-hidden="true" />
                </button>
              ) : null}
            </div>
          </>
        )}
      </div>
    </figure>
  );
}
