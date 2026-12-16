import type { MouseEvent, PointerEvent } from "react";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { claimMediaFocus, onMediaFocus, onStopAllLivePhotos } from "@/lib/mediaFocus";
import type { EchoImage } from "../model/types";
import { EchoLiveBadge } from "./EchoLiveBadge";

const LONG_PRESS_MS = 300;
const MOVE_TOLERANCE = 10;

type PlayMode = "preview" | "full" | null;

interface Press {
  id: number;
  x: number;
  y: number;
  timer: number;
}

export interface EchoLivePhotoProps {
  image: EchoImage;
  videoSrc: string;
  /** `single` and `strip` are stills with an inline clip; `viewer` sizes to the lightbox stage. */
  variant: "single" | "strip" | "viewer";
  priority?: boolean;
  onOpen?: (event: MouseEvent<HTMLButtonElement>) => void;
}

function stillImageClass(variant: EchoLivePhotoProps["variant"]): string {
  switch (variant) {
    case "single":
      return "block h-auto max-h-[var(--echo-media-height)] w-auto max-w-full rounded-media object-cover";
    case "strip":
      return "block h-full w-auto rounded-media object-cover";
    case "viewer":
      return "echo-viewer__image";
  }
}

/**
 * A Live Photo as one visual object: the still stays the base layer and the
 * paired clip fades in above it. The clip never shows a play button and never
 * changes the box; hover plays it muted, a press-and-hold or the badge plays it
 * with sound, and audible playback takes the floor from any other media.
 */
export function EchoLivePhoto({
  image,
  videoSrc,
  variant,
  priority = false,
  onOpen,
}: EchoLivePhotoProps) {
  const { t } = useTranslation();
  const [playing, setPlaying] = useState(false);
  const [failed, setFailed] = useState(false);
  const videoRef = useRef<HTMLVideoElement>(null);
  const tokenRef = useRef(0);
  const modeRef = useRef<PlayMode>(null);
  const pressRef = useRef<Press | null>(null);
  const heldRef = useRef(false);

  const stop = useCallback(() => {
    tokenRef.current += 1;
    modeRef.current = null;
    const video = videoRef.current;
    if (video) {
      video.pause();
      video.muted = true;
    }
    setPlaying(false);
  }, []);

  const cancelPress = useCallback(() => {
    const press = pressRef.current;
    if (!press) return;
    window.clearTimeout(press.timer);
    pressRef.current = null;
  }, []);

  const start = useCallback(
    async (withSound: boolean) => {
      const video = videoRef.current;
      if (!video) return;
      const token = ++tokenRef.current;
      modeRef.current = withSound ? "full" : "preview";
      video.muted = !withSound;
      try {
        video.currentTime = 0;
      } catch {
        // Not seekable yet; play() will start at the beginning.
      }
      setPlaying(true);
      try {
        await video.play();
        if (withSound && token === tokenRef.current) claimMediaFocus(video);
      } catch (error) {
        if (token !== tokenRef.current) return;
        if (
          withSound &&
          error instanceof DOMException &&
          error.name === "NotAllowedError"
        ) {
          video.muted = true;
          try {
            await video.play();
            return;
          } catch {
            if (token !== tokenRef.current) return;
          }
        }
        stop();
      }
    },
    [stop],
  );

  const toggle = useCallback(() => {
    if (modeRef.current === "full") stop();
    else void start(true);
  }, [start, stop]);

  useEffect(() => {
    const video = videoRef.current;
    const offFocus = onMediaFocus((owner) => {
      if (video && owner !== video) stop();
    });
    const offStop = onStopAllLivePhotos(() => {
      cancelPress();
      heldRef.current = false;
      stop();
    });
    return () => {
      offFocus();
      offStop();
      cancelPress();
      tokenRef.current += 1;
      video?.pause();
    };
  }, [cancelPress, stop]);

  const handlePointerEnter = (event: PointerEvent<HTMLDivElement>) => {
    if (
      event.pointerType !== "mouse" ||
      modeRef.current ||
      !window.matchMedia("(hover: hover) and (pointer: fine)").matches ||
      window.matchMedia("(prefers-reduced-motion: reduce)").matches
    ) {
      return;
    }
    void start(false);
  };

  const handlePointerLeave = (event: PointerEvent<HTMLDivElement>) => {
    if (event.pointerType === "mouse" && modeRef.current === "preview") stop();
  };

  const handlePointerDown = (event: PointerEvent<HTMLDivElement>) => {
    if (event.pointerType === "mouse" || !event.isPrimary) return;
    const target = event.target;
    if (target instanceof Element && target.closest("[data-live-photo-badge]")) return;
    cancelPress();
    heldRef.current = false;
    const id = event.pointerId;
    const x = event.clientX;
    const y = event.clientY;
    const timer = window.setTimeout(() => {
      heldRef.current = true;
      void start(true);
    }, LONG_PRESS_MS);
    pressRef.current = { id, x, y, timer };
  };

  const handlePointerMove = (event: PointerEvent<HTMLDivElement>) => {
    const press = pressRef.current;
    if (!press || press.id !== event.pointerId || heldRef.current) return;
    if (Math.hypot(event.clientX - press.x, event.clientY - press.y) > MOVE_TOLERANCE) {
      cancelPress();
    }
  };

  const handlePointerRelease = (event: PointerEvent<HTMLDivElement>) => {
    const press = pressRef.current;
    if (!press || press.id !== event.pointerId) return;
    cancelPress();
    if (heldRef.current && modeRef.current === "full") stop();
  };

  const handleContextMenu = (event: MouseEvent<HTMLDivElement>) => {
    if (pressRef.current || heldRef.current || modeRef.current === "full") {
      event.preventDefault();
    }
  };

  const handleClickCapture = (event: MouseEvent<HTMLDivElement>) => {
    if (!heldRef.current) return;
    event.preventDefault();
    event.stopPropagation();
    heldRef.current = false;
  };

  const stillImage = (
    <img
      src={image.src}
      alt={image.alt || t("echoCard.image")}
      width={image.width}
      height={image.height}
      loading={priority ? "eager" : "lazy"}
      decoding="async"
      draggable={false}
      style={
        variant === "strip" && image.width && image.height
          ? { aspectRatio: `${image.width} / ${image.height}` }
          : undefined
      }
      className={`echo-live-photo-still-img ${stillImageClass(variant)}`}
    />
  );

  let still;
  if (onOpen) {
    still = (
      <button
        type="button"
        aria-haspopup="dialog"
        aria-label={
          image.alt ? `${t("echoCard.openImage")}: ${image.alt}` : t("echoCard.openImage")
        }
        onClick={onOpen}
        className={
          variant === "strip"
            ? "echo-live-photo-still block h-full cursor-zoom-in rounded-media focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
            : "echo-live-photo-still block cursor-zoom-in rounded-media focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
        }
      >
        {stillImage}
      </button>
    );
  } else {
    still = <span className="echo-live-photo-still block">{stillImage}</span>;
  }

  return (
    <div
      className={`echo-live-photo echo-live-photo-frame echo-live-photo--${variant}${
        playing ? " is-playing" : ""
      }`}
      onPointerEnter={handlePointerEnter}
      onPointerLeave={handlePointerLeave}
      onPointerDown={handlePointerDown}
      onPointerMove={handlePointerMove}
      onPointerUp={handlePointerRelease}
      onPointerCancel={handlePointerRelease}
      onContextMenu={handleContextMenu}
      onClickCapture={handleClickCapture}
      onDragStart={(event) => event.preventDefault()}
    >
      {still}
      <video
        ref={videoRef}
        src={videoSrc}
        muted
        playsInline
        preload="none"
        disablePictureInPicture
        disableRemotePlayback
        aria-hidden="true"
        tabIndex={-1}
        className="echo-live-photo-video"
        onEnded={stop}
        onError={() => {
          stop();
          setFailed(true);
        }}
        onLoadStart={() => setFailed(false)}
      />
      {failed ? null : <EchoLiveBadge playing={playing} onToggle={toggle} />}
    </div>
  );
}
