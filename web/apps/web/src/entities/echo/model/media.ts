import type {
  EchoAttachmentPlan,
  EchoBlock,
  EchoDocument,
  EchoImage,
  EchoMediaFile,
} from "./types";

/**
 * Structural inputs: the model never imports the generated contract. The API
 * layer adapts a wire Attachment to this shape and supplies the URL resolver.
 */
/** The subset of MotionMeta both a still and a movie may carry. */
export interface MotionLike {
  /** `pair` for a still plus movie, `single` for an Android motion photo. */
  family?: string;
  role?: string;
  /** protojson emits `groupId`; snapshots from older peers may use `group_id`. */
  groupId?: string;
  group_id?: string;
}

export interface AttachmentFileLike {
  id?: string;
  label?: string;
  alt?: string;
  mimeType?: string;
  sizeBytes?: string;
  externalUrl?: string;
  version?: string;
  meta?: {
    image?: { width?: number; height?: number; motion?: MotionLike | null };
    video?: {
      width?: number;
      height?: number;
      duration?: string;
      motion?: MotionLike | null;
    };
    audio?: { duration?: string } | null;
    document?: unknown;
  };
}

export interface AttachmentLike {
  position?: number;
  file?: AttachmentFileLike;
}

function positive(value: number | undefined): number | undefined {
  return typeof value === "number" && value > 0 ? value : undefined;
}

/** Reads the protobuf JSON form of a duration such as `"12.5s"` into milliseconds. */
function durationMsFromProto(duration: string | undefined): number | undefined {
  if (!duration) return undefined;
  const match = /^(\d+)(?:\.(\d{1,9}))?s$/.exec(duration.trim());
  if (!match) return undefined;
  const seconds = Number(match[1]);
  const fraction = match[2] ? Number(`0.${match[2]}`) : 0;
  const ms = Math.round((seconds + fraction) * 1000);
  return Number.isFinite(ms) && ms > 0 ? ms : undefined;
}

function categoryOf(file: AttachmentFileLike): "image" | "video" | "audio" | "document" {
  if (file.meta?.image) return "image";
  if (file.meta?.video) return "video";
  if (file.meta?.audio) return "audio";
  if (file.meta?.document) return "document";

  const mime = file.mimeType ?? "";
  if (mime.startsWith("image/")) return "image";
  if (mime.startsWith("video/")) return "video";
  if (mime.startsWith("audio/")) return "audio";
  return "document";
}

function displayName(file: AttachmentFileLike): string {
  return file.label?.trim() || "attachment";
}

function motionGroupId(motion: MotionLike | null | undefined): string | undefined {
  const group = motion?.groupId?.trim() || motion?.group_id?.trim() || "";
  return group === "" ? undefined : group;
}

function isPairedStill(motion: MotionLike): boolean {
  return motion.family === "pair" || motion.role === "still";
}

function embeddedMotionHref(src: string): string {
  return `${src}${src.includes("?") ? "&" : "?"}motion=true`;
}

/**
 * Bucket ordered attachments into the four presentations every surface knows.
 *
 * `suppressMedia` carries the one meaning the stored arrangement still has:
 * `layout: "none"` hid images, audio, and video. Documents stay visible — a
 * file reference the author attached is not decoration.
 */
export function resolveMediaPlan(
  attachments: readonly AttachmentLike[],
  href: (file: AttachmentFileLike) => string,
  suppressMedia = false,
): EchoAttachmentPlan {
  const ordered = attachments
    .map((attachment, index) => ({ attachment, index }))
    .sort(
      (a, b) => (a.attachment.position ?? 0) - (b.attachment.position ?? 0) || a.index - b.index,
    )
    .map(({ attachment }) => attachment);

  const images: EchoImage[] = [];
  const audio: EchoMediaFile[] = [];
  const video: EchoMediaFile[] = [];
  const documents: EchoDocument[] = [];

  // A paired clip may appear before its still in the attachment order.
  const pairClips = new Map<string, string>();
  for (const attachment of ordered) {
    const file = attachment.file;
    if (!file?.id || categoryOf(file) !== "video") continue;
    const group = motionGroupId(file.meta?.video?.motion);
    if (group) pairClips.set(group, href(file));
  }

  for (const attachment of ordered) {
    const file = attachment.file;
    if (!file?.id) continue;

    const category = categoryOf(file);
    const src = href(file);

    if (category === "image") {
      if (suppressMedia) continue;
      const imageMeta = file.meta?.image;
      const motion = imageMeta?.motion;
      const group = motionGroupId(motion);
      let videoSrc: string | undefined;
      if (motion) {
        if (isPairedStill(motion) || (group !== undefined && pairClips.has(group))) {
          videoSrc = group ? pairClips.get(group) : undefined;
        } else {
          videoSrc = embeddedMotionHref(src);
        }
      }
      images.push({
        id: file.id,
        src,
        // An authored description wins; the label is the fallback every reader
        // already understands, never a second source of truth.
        alt: file.alt?.trim() || file.label?.trim() || "",
        width: positive(imageMeta?.width),
        height: positive(imageMeta?.height),
        livePhoto: Boolean(motion),
        livePhotoGroupId: group,
        videoSrc,
      });
      continue;
    }

    if (category === "audio") {
      if (suppressMedia) continue;
      audio.push({
        id: file.id,
        src,
        name: displayName(file),
        mimeType: file.mimeType ?? "",
        durationMs: durationMsFromProto(file.meta?.audio?.duration),
      });
      continue;
    }

    if (category === "video") {
      if (suppressMedia) continue;
      const videoMeta = file.meta?.video;
      video.push({
        id: file.id,
        src,
        name: displayName(file),
        mimeType: file.mimeType ?? "",
        motionGroupId: motionGroupId(videoMeta?.motion),
        durationMs: durationMsFromProto(videoMeta?.duration),
        width: positive(videoMeta?.width),
        height: positive(videoMeta?.height),
      });
      continue;
    }

    documents.push({
      id: file.id,
      href: src,
      name: displayName(file),
      mimeType: file.mimeType ?? "",
      size: Number(file.sizeBytes ?? 0),
    });
  }

  return {
    images,
    audio,
    video,
    documents,
    hasMedia: images.length > 0 || audio.length > 0 || video.length > 0,
  };
}

/** Fold content and the attachment plan into the exact render order. */
export function buildEchoBlocks(content: string, plan: EchoAttachmentPlan): EchoBlock[] {
  const body = content.trim();
  const hasAttachments = plan.hasMedia || plan.documents.length > 0;

  if (!body && !hasAttachments) return [];
  if (!body) return [{ kind: "attachments", plan }];
  if (!hasAttachments) return [{ kind: "markdown", source: content }];

  // The feed card reads body-first: the media strip always follows the text.
  return [
    { kind: "markdown", source: content },
    { kind: "attachments", plan },
  ];
}
