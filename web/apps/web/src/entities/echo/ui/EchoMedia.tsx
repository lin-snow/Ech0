import { cn } from "@ech0/ui/cn";
import { FileText } from "lucide-react";
import type { MouseEvent } from "react";
import { useTranslation } from "react-i18next";
import { formatBytes } from "@/lib/date";
import type { EchoAttachmentPlan, EchoImage } from "../model/types";
import { EchoAudioPlayer } from "./EchoAudioPlayer";
import { EchoLivePhoto } from "./EchoLivePhoto";
import { EchoVideoPlayer } from "./EchoVideoPlayer";
import { useEchoViewer } from "./viewerContext";

export interface EchoMediaProps {
  plan: EchoAttachmentPlan;
  /** Above-the-fold rows load their media eagerly; the rest stay lazy. */
  priority?: boolean;
  className?: string;
}

/**
 * The Echo's attachments.
 *
 * Images keep their own ratio: one still sizes to its natural shape under the
 * strip height, and several become a horizontal strip that overflows without a
 * scrollbar. Images open in the full-screen viewer. A Live Photo stays one
 * still: hover plays its clip muted, press-and-hold or the badge plays it with
 * sound, and the movie half of a pair never appears as its own video. Audio
 * and standalone videos use custom players; a video expands into the viewer
 * with its playback position intact.
 */
export function EchoMedia({ plan, priority = false, className }: EchoMediaProps) {
  const { t } = useTranslation();
  const viewer = useEchoViewer();
  const pairedSources = new Set(
    plan.images.flatMap((image) => (image.videoSrc ? [image.videoSrc] : [])),
  );
  const videos = plan.video.filter((file) => !pairedSources.has(file.src));
  const still = plan.images.length === 1 ? plan.images[0] : undefined;
  const hasMedia = plan.images.length > 0 || videos.length > 0 || plan.audio.length > 0;

  if (!hasMedia && plan.documents.length === 0) return null;

  const openImage = (event: MouseEvent<HTMLButtonElement>, imageIndex: number) => {
    event.stopPropagation();
    viewer?.open(plan, imageIndex);
  };

  return (
    <div className={cn("flex flex-col gap-sm", className)}>
      {still ? (
        <figure className="relative inline-block max-w-full self-start">
          {still.videoSrc ? (
            <EchoLivePhoto
              image={still}
              videoSrc={still.videoSrc}
              variant="single"
              priority={priority}
              onOpen={(event) => openImage(event, 0)}
            />
          ) : (
            <SingleImage
              image={still}
              priority={priority}
              onOpen={(event) => openImage(event, 0)}
            />
          )}
        </figure>
      ) : null}

      {plan.images.length > 1 ? (
        <div className="echo-media" role="group" aria-label={t("echoCard.image")}>
          {plan.images.map((image, index) => (
            <figure
              key={`${image.id}-${index}`}
              className="relative h-full shrink-0 snap-start"
            >
              {image.videoSrc ? (
                <EchoLivePhoto
                  image={image}
                  videoSrc={image.videoSrc}
                  variant="strip"
                  priority={priority}
                  onOpen={(event) => openImage(event, index)}
                />
              ) : (
                <button
                  type="button"
                  aria-haspopup="dialog"
                  aria-label={
                    image.alt ? `${t("echoCard.openImage")}: ${image.alt}` : t("echoCard.openImage")
                  }
                  onClick={(event) => openImage(event, index)}
                  className="relative block h-full cursor-zoom-in rounded-media outline-none"
                >
                  <img
                    src={image.src}
                    alt={image.alt || t("echoCard.image")}
                    width={image.width}
                    height={image.height}
                    loading={priority ? "eager" : "lazy"}
                    decoding="async"
                    style={
                      image.width && image.height
                        ? { aspectRatio: `${image.width} / ${image.height}` }
                        : undefined
                    }
                    className="block h-full w-auto rounded-media object-cover"
                  />
                </button>
              )}
            </figure>
          ))}
        </div>
      ) : null}

       {videos.map((file) => (
        <EchoVideoPlayer
          key={file.id}
          file={file}
          onOpenViewer={
            viewer ? (playback) => viewer.openVideo(file, playback) : undefined
          }
        />
      ))}

      {plan.audio.map((file) => (
        <EchoAudioPlayer key={file.id} file={file} />
      ))}

      {plan.documents.length > 0 ? (
        <ul className="flex flex-col gap-xs">
          {plan.documents.map((document) => (
            <li key={document.id}>
              <a
                href={document.href}
                target="_blank"
                rel="noreferrer"
                className="flex items-center gap-sm border border-line px-sm py-xs text-meta text-ink-2 transition-colors hover:border-line-strong hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
              >
                <FileText size={14} aria-hidden="true" className="shrink-0" />
                <span className="truncate">{document.name}</span>
                {document.size > 0 ? (
                  <span className="ms-auto shrink-0 text-micro text-muted">
                    {formatBytes(document.size)}
                  </span>
                ) : null}
              </a>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}

function SingleImage({
  image,
  priority,
  onOpen,
}: {
  image: EchoImage;
  priority: boolean;
  onOpen: (event: MouseEvent<HTMLButtonElement>) => void;
}) {
  const { t } = useTranslation();

  return (
    <button
      type="button"
      aria-haspopup="dialog"
      aria-label={
        image.alt ? `${t("echoCard.openImage")}: ${image.alt}` : t("echoCard.openImage")
      }
      onClick={onOpen}
      className="relative block cursor-zoom-in rounded-media outline-none"
    >
      <img
        src={image.src}
        alt={image.alt || t("echoCard.image")}
        width={image.width}
        height={image.height}
        loading={priority ? "eager" : "lazy"}
        decoding="async"
        className="block h-auto max-h-[var(--echo-media-height)] w-auto max-w-full rounded-media object-cover"
      />
    </button>
  );
}
