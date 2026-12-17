import type {
  EchoDraft,
  EchoExtensionDraft,
  LivePhotoFamily,
  MotionRole,
  Visibility,
} from "@ech0/api-client";
import { isImageMedia, isVideoMedia } from "@/lib/media/heic/detect";
import type { TagRef } from "@/shared/ui/TagLink";

/** The media kinds the attachment editor offers; one Echo keeps exactly one. */
export type MediaKind = "image" | "audio" | "video" | "live";
export type AttachmentStatus = "preparing" | "uploading" | "ready" | "failed";

/** One stored file in an Echo draft. A Live Photo contributes two parts. */
export interface AttachmentPart {
  fileId: string;
  role?: MotionRole;
}

/** One row in the attachment editor: a single asset, not a single upload. */
/** What a row can say when it fails: a locale key, never a raw error string. */
export type AttachmentError =
  | "composer.attachment.failed"
  | "composer.attachment.live.notDetected"
  | "composer.attachment.live.reason.noEmbeddedVideo"
  | "composer.attachment.live.reason.identifierMismatch"
  | "composer.attachment.live.reason.missingIdentifier"
  | "composer.attachment.live.reason.wrongKind";

export interface ComposerAttachment {
  id: string;
  kind: MediaKind;
  name: string;
  size: number;
  status: AttachmentStatus;
  progress: number;
  /** The row's thumbnail: the still of a Live Photo, the file otherwise. */
  previewFileId: string | null;
  /** Files in the order the Echo stores them, filled once the row is ready. */
  parts: AttachmentPart[];
  /** Kept so a failed row can retry without the picker. */
  sources: File[];
  /** Which Live Photo shape the sources form; unused by other kinds. */
  family?: LivePhotoFamily;
  /** Why the row failed, as a translation key. */
  error?: AttachmentError;
  /**
   * The Echo already stored these files. An edit row is not owned by this
   * composer session, so removing it detaches the file without deleting it.
   */
  persisted?: boolean;
}

/** The composer's ceilings, mirroring what one Echo may carry. */
export const MEDIA_LIMITS = {
  image: 9,
  audio: 1,
  video: 1,
  live: 1,
} as const satisfies Record<MediaKind, number>;

/** What the file picker offers per kind. Live Photos carry both halves. */
export const MEDIA_ACCEPT = {
  image: "image/*,.heic,.heif",
  audio: "audio/*",
  video: "video/*",
  live: "image/*,video/*,.heic,.heif",
} as const satisfies Record<MediaKind, string>;

export type AttachmentRejection =
  | "kind"
  | "type"
  | "image"
  | "single"
  | "livePair"
  | "liveSingle";

/** Why `incoming` files of `kind` cannot join the current rows, if they cannot. */
export function rejectionOf(
  rows: readonly ComposerAttachment[],
  kind: MediaKind,
  incoming: readonly File[],
  family: LivePhotoFamily = "android",
): AttachmentRejection | null {
  if (rows.length > 0 && rows[0]?.kind !== kind) return "kind";
  if (kind === "live") {
    if (rows.length >= MEDIA_LIMITS.live) return "single";
    if (family === "apple" && incoming.length !== 2) return "livePair";
    if (family === "android" && incoming.length !== 1) return "liveSingle";
    const media = incoming.every((file) => isImageMedia(file) || isVideoMedia(file));
    return media ? null : "type";
  }

  const prefix = `${kind}/`;
  const matchesKind =
    kind === "image"
      ? (file: File) => isImageMedia(file)
      : (file: File) => file.type.startsWith(prefix);
  if (!incoming.every(matchesKind)) return "type";
  if (kind === "image") return rows.length + incoming.length > MEDIA_LIMITS.image ? "image" : null;
  return rows.length + incoming.length > MEDIA_LIMITS[kind] ? "single" : null;
}

const UNITS = ["B", "KB", "MB", "GB"] as const;

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "";
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < UNITS.length - 1) {
    value /= 1024;
    unit += 1;
  }
  const rounded = value >= 10 || unit === 0 ? Math.round(value) : Math.round(value * 10) / 10;
  return `${rounded} ${UNITS[unit]}`;
}

export type PublishBlocker = "empty" | "preparing" | "uploading" | "failed";

/** The whole draft. Publishing reads nothing else. */
export interface ComposerState {
  content: string;
  attachments: readonly ComposerAttachment[];
  tags: readonly TagRef[];
  visibility: Visibility;
  extension: EchoExtensionDraft | null;
}

export function publishBlocker(state: ComposerState): PublishBlocker | null {
  if (state.attachments.some((row) => row.status === "failed")) return "failed";
  if (state.attachments.some((row) => row.status === "preparing")) return "preparing";
  if (state.attachments.some((row) => row.status === "uploading")) return "uploading";
  if (!state.content.trim() && state.attachments.length === 0) return "empty";
  return null;
}

export function toEchoDraft(state: ComposerState): EchoDraft {
  const parts = state.attachments
    .filter((row) => row.status === "ready")
    .flatMap((row) => row.parts);

  return {
    kind: "echo",
    content: state.content,
    attachments: parts.map((part, position) => ({ fileId: part.fileId, position })),
    visibility: state.visibility,
    extension: state.extension ?? undefined,
    tagIds: state.tags.map((tag) => tag.id),
  };
}
