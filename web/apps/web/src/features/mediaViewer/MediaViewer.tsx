import {
  Dialog,
  DialogBackdrop,
  DialogClose,
  DialogPopup,
  DialogPortal,
  DialogTitle,
} from "@ech0/ui/dialog";
import { ChevronLeft, ChevronRight, X } from "lucide-react";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { EchoLivePhoto, EchoVideoPlayer } from "@/entities/echo";
import type {
  EchoAttachmentPlan,
  EchoMediaFile,
  EchoVideoPlayback,
} from "@/entities/echo";
import { stopAllLivePhotos } from "@/lib/mediaFocus";

const ARROW_SIZE = 40;
const EDGE_INSET = 4;

export type ViewerSession =
  | { key: number; kind: "gallery"; plan: EchoAttachmentPlan; index: number }
  | { key: number; kind: "video"; file: EchoMediaFile; playback?: EchoVideoPlayback };

export interface MediaViewerProps {
  open: boolean;
  session: ViewerSession | null;
  onOpenChange: (open: boolean) => void;
  onOpenChangeComplete: (open: boolean) => void;
}

/**
 * The full-screen media viewer. Images use a snap carousel with the active
 * image centred and neighbours peeking in; standalone clips play in the same
 * dialog with the player controls mounted once at full size.
 */
export function MediaViewer({
  open,
  session,
  onOpenChange,
  onOpenChangeComplete,
}: MediaViewerProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange} onOpenChangeComplete={onOpenChangeComplete}>
      <DialogPortal>
        <DialogBackdrop className="bg-page" />
        <DialogPopup className="echo-viewer top-0 left-0 h-dvh max-h-none w-screen max-w-none translate-x-0 translate-y-0 gap-0 overflow-hidden rounded-none border-0 bg-page p-0 text-ink shadow-none">
          {session?.kind === "gallery" ? (
            <GalleryViewer
              key={session.key}
              plan={session.plan}
              initialIndex={session.index}
              onDismiss={() => onOpenChange(false)}
            />
          ) : session?.kind === "video" ? (
            <VideoViewer
              key={session.key}
              file={session.file}
              playback={session.playback}
              onDismiss={() => onOpenChange(false)}
            />
          ) : null}
        </DialogPopup>
      </DialogPortal>
    </Dialog>
  );
}

function ViewerCloseButton({ label }: { label: string }) {
  return (
    <DialogClose
      type="button"
      aria-label={label}
      className="echo-viewer__close flex size-10 cursor-pointer items-center justify-center rounded-pill bg-viewer-control text-overlay-ink transition duration-150 ease-standard hover:bg-viewer-control-hover active:scale-95 motion-reduce:transition-none after:absolute after:-inset-1 after:content-['']"
    >
      <X size={18} strokeWidth={1.8} aria-hidden="true" />
    </DialogClose>
  );
}

function VideoViewer({
  file,
  playback,
  onDismiss,
}: {
  file: EchoMediaFile;
  playback?: EchoVideoPlayback;
  onDismiss: () => void;
}) {
  const { t } = useTranslation();

  return (
    <>
      <DialogTitle className="sr-only">{t("echoCard.videoViewerLabel")}</DialogTitle>
      <div className="echo-viewer__top">
        <p
          className="echo-viewer__position max-w-[60vw] truncate text-meta text-muted"
          title={file.name}
        >
          {file.name}
        </p>
        <ViewerCloseButton label={t("echoCard.closeVideo")} />
      </div>
      <div
        className="echo-viewer__video-stage"
        onClick={(event) => {
          if (event.target === event.currentTarget) onDismiss();
        }}
      >
        <EchoVideoPlayer
          file={file}
          variant="viewer"
          initialTime={playback?.currentTime ?? 0}
          autoPlay={playback?.playing ?? false}
        />
      </div>
    </>
  );
}

interface GalleryViewerProps {
  plan: EchoAttachmentPlan;
  initialIndex: number;
  onDismiss: () => void;
}

function GalleryViewer({ plan, initialIndex, onDismiss }: GalleryViewerProps) {
  const { t } = useTranslation();
  const images = plan.images;
  const count = images.length;
  const viewportRef = useRef<HTMLDivElement | null>(null);
  const slideRefs = useRef<Array<HTMLElement | null>>([]);
  const pendingTargetRef = useRef<number | null>(null);
  const [activeIndex, setActiveIndex] = useState(() => clampIndex(initialIndex, count));
  const [padding, setPadding] = useState({ start: 0, end: 0 });
  const [arrowInset, setArrowInset] = useState(16);

  const activeIndexRef = useRef(activeIndex);
  useLayoutEffect(() => {
    activeIndexRef.current = activeIndex;
  }, [activeIndex]);

  useLayoutEffect(() => {
    stopAllLivePhotos();
    return () => stopAllLivePhotos();
  }, [activeIndex]);

  const scrollToSlide = useCallback((index: number, behavior: ScrollBehavior) => {
    const viewport = viewportRef.current;
    const slide = slideRefs.current[index];
    if (!viewport || !slide || typeof viewport.scrollTo !== "function") return;

    const viewportRect = viewport.getBoundingClientRect();
    const slideRect = slide.getBoundingClientRect();
    const delta =
      slideRect.left + slideRect.width / 2 - (viewportRect.left + viewport.clientWidth / 2);
    viewport.scrollTo({ left: viewport.scrollLeft + delta, behavior });
  }, []);

  const updateArrowInset = useCallback((viewport: HTMLElement, slide: HTMLElement) => {
    const gap = Number.parseFloat(window.getComputedStyle(viewport).columnGap) || 12;
    const inset = Math.max(
      EDGE_INSET,
      viewport.clientWidth / 2 - slide.offsetWidth / 2 - gap - ARROW_SIZE,
    );
    setArrowInset((prev) => (Math.abs(prev - inset) > 0.5 ? inset : prev));
  }, []);

  const measure = useCallback(() => {
    const viewport = viewportRef.current;
    if (!viewport) return;
    const first = slideRefs.current[0];
    const last = slideRefs.current[count - 1];
    if (!first || !last) return;

    const start = Math.max(0, (viewport.clientWidth - first.offsetWidth) / 2);
    const end = Math.max(0, (viewport.clientWidth - last.offsetWidth) / 2);
    setPadding((prev) => (prev.start === start && prev.end === end ? prev : { start, end }));

    const active = slideRefs.current[clampIndex(activeIndexRef.current, count)];
    if (active) updateArrowInset(viewport, active);
  }, [count, updateArrowInset]);

  useLayoutEffect(() => {
    measure();
    const viewport = viewportRef.current;
    if (!viewport) return;

    const observer = new ResizeObserver(() => measure());
    observer.observe(viewport);
    for (const slide of slideRefs.current) {
      if (slide) observer.observe(slide);
    }
    return () => observer.disconnect();
  }, [measure]);

  // Centring the first and last slides needs trailing padding, so position the
  // active slide again whenever that padding (or a slide's size) changes.
  useLayoutEffect(() => {
    scrollToSlide(activeIndexRef.current, "auto");
    const viewport = viewportRef.current;
    const slide = slideRefs.current[clampIndex(activeIndexRef.current, count)];
    if (viewport && slide) updateArrowInset(viewport, slide);
  }, [padding, count, scrollToSlide, updateArrowInset]);

  useLayoutEffect(() => {
    const viewport = viewportRef.current;
    const slide = slideRefs.current[clampIndex(activeIndex, count)];
    if (viewport && slide) updateArrowInset(viewport, slide);
  }, [activeIndex, count, updateArrowInset]);

  const goTo = useCallback(
    (index: number) => {
      if (count <= 1) return;
      const next = clampIndex(index, count);
      pendingTargetRef.current = next;
      setActiveIndex(next);
      scrollToSlide(next, prefersReducedMotion() ? "auto" : "smooth");
    },
    [count, scrollToSlide],
  );

  const handleScroll = useCallback(() => {
    const viewport = viewportRef.current;
    if (!viewport) return;
    const center = viewport.getBoundingClientRect().left + viewport.clientWidth / 2;

    const pending = pendingTargetRef.current;
    if (pending !== null) {
      const target = slideRefs.current[pending];
      if (target) {
        const rect = target.getBoundingClientRect();
        if (Math.abs(rect.left + rect.width / 2 - center) > 3) return;
      }
      pendingTargetRef.current = null;
      return;
    }

    let nearest = 0;
    let best = Number.POSITIVE_INFINITY;
    for (let index = 0; index < count; index += 1) {
      const slide = slideRefs.current[index];
      if (!slide) continue;
      const rect = slide.getBoundingClientRect();
      const distance = Math.abs(rect.left + rect.width / 2 - center);
      if (distance < best) {
        best = distance;
        nearest = index;
      }
    }
    setActiveIndex((prev) => (prev === nearest ? prev : nearest));
  }, [count]);

  const releasePending = useCallback(() => {
    pendingTargetRef.current = null;
  }, []);

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return;
      const target = event.target;
      if (
        target instanceof HTMLElement &&
        (target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName))
      ) {
        return;
      }

      if (event.key === "ArrowLeft") {
        event.preventDefault();
        goTo(activeIndex - 1);
      } else if (event.key === "ArrowRight") {
        event.preventDefault();
        goTo(activeIndex + 1);
      } else if (event.key === "Home") {
        event.preventDefault();
        goTo(0);
      } else if (event.key === "End") {
        event.preventDefault();
        goTo(count - 1);
      }
    };

    // Base UI's dialog stops keydown propagation below window; capture runs first.
    window.addEventListener("keydown", handleKeyDown, true);
    return () => window.removeEventListener("keydown", handleKeyDown, true);
  }, [activeIndex, count, goTo]);

  if (count === 0) return null;

  return (
    <>
      <DialogTitle className="sr-only">{t("echoCard.viewerLabel")}</DialogTitle>

      <div className="echo-viewer__top">
        {count > 1 ? (
          <p
            className="echo-viewer__position text-meta text-muted"
            aria-live="polite"
            aria-atomic="true"
          >
            {t("echoCard.imagePosition", { index: activeIndex + 1, count })}
          </p>
        ) : null}
        <ViewerCloseButton label={t("echoCard.closeImage")} />
      </div>

      <div
        ref={viewportRef}
        className="echo-viewer__viewport"
        role="region"
        aria-roledescription="carousel"
        aria-label={t("echoCard.image")}
        data-single={count <= 1 ? "true" : undefined}
        style={{ paddingInlineStart: padding.start, paddingInlineEnd: padding.end }}
        onClick={(event) => {
          if (event.target === event.currentTarget) onDismiss();
        }}
        onPointerDown={releasePending}
        onScroll={handleScroll}
        onWheel={releasePending}
      >
        {images.map((image, index) => (
          <figure
            key={`${image.id}-${index}`}
            ref={(node) => {
              slideRefs.current[index] = node;
            }}
            className="echo-viewer__slide"
            data-active={index === activeIndex ? "true" : "false"}
          >
            {image.videoSrc ? (
              <EchoLivePhoto
                image={image}
                videoSrc={image.videoSrc}
                variant="viewer"
                priority={index === activeIndex}
              />
            ) : (
              <img
                src={image.src}
                alt={image.alt || t("echoCard.image")}
                width={image.width}
                height={image.height}
                loading={index === activeIndex ? "eager" : "lazy"}
                decoding="async"
                draggable={false}
                className="echo-viewer__image"
              />
            )}
          </figure>
        ))}
      </div>

      {count > 1 ? (
        <>
          <button
            type="button"
            aria-label={t("echoCard.previousImage")}
            disabled={activeIndex === 0}
            onClick={() => goTo(activeIndex - 1)}
            style={{ left: `max(${arrowInset}px, env(safe-area-inset-left, 0px))` }}
            className="echo-viewer__arrow flex size-10 cursor-pointer items-center justify-center rounded-pill bg-viewer-control text-overlay-ink transition duration-150 ease-standard hover:bg-viewer-control-hover active:scale-95 disabled:cursor-default disabled:opacity-35 motion-reduce:transition-none after:absolute after:-inset-1 after:content-['']"
          >
            <ChevronLeft size={20} strokeWidth={1.8} aria-hidden="true" />
          </button>
          <button
            type="button"
            aria-label={t("echoCard.nextImage")}
            disabled={activeIndex === count - 1}
            onClick={() => goTo(activeIndex + 1)}
            style={{ right: `max(${arrowInset}px, env(safe-area-inset-right, 0px))` }}
            className="echo-viewer__arrow flex size-10 cursor-pointer items-center justify-center rounded-pill bg-viewer-control text-overlay-ink transition duration-150 ease-standard hover:bg-viewer-control-hover active:scale-95 disabled:cursor-default disabled:opacity-35 motion-reduce:transition-none after:absolute after:-inset-1 after:content-['']"
          >
            <ChevronRight size={20} strokeWidth={1.8} aria-hidden="true" />
          </button>
        </>
      ) : null}
    </>
  );
}

function clampIndex(index: number, count: number): number {
  if (count <= 0) return 0;
  return Math.min(Math.max(index, 0), count - 1);
}

function prefersReducedMotion(): boolean {
  return (
    typeof window !== "undefined" &&
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  );
}
