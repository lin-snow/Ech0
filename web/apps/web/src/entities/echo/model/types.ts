import type { EchoExtensionView } from "./extension";

/**
 * The presentation contract for one Echo.
 *
 * Components never receive a wire `Echo`: the API layer resolves URLs, folds
 * optional fields into stable values, and decides block order once. That keeps
 * the timeline, detail, and circle surfaces sharing a single body renderer.
 *
 * The stored media arrangement is not here: the frame decides how a body looks,
 * and `presentEcho` already answered the one question the stored value still
 * asks — whether the author hid their media.
 */
export type EchoVisibility = "public" | "protected" | "private";

export type EchoKind = "echo" | "article";

export type EchoStatus = "draft" | "published";

export interface EchoTagRef {
  id: string;
  label: string;
}

/** A per-reaction aggregate. The key stays a string so the catalog can grow. */
export interface EchoReaction {
  key: string;
  emoji: string;
  count: number;
  reacted: boolean;
}

/** The binary like aggregate. Anonymous Visitors count toward `count`. */
export interface EchoLikes {
  count: number;
  liked: boolean;
}

export interface EchoImage {
  id: string;
  src: string;
  alt: string;
  width?: number;
  height?: number;
  livePhoto: boolean;
  /**
   * The Live Photo group this still belongs to. The paired movie carries the
   * same id, which is how the lightbox finds a clip to play.
   */
  livePhotoGroupId?: string;
  /**
   * Where the motion clip is served: the paired movie's URL, or the still's
   * own URL with `motion=true` for an Android motion photo. Absent when the
   * metadata has no playable clip (for example a half pair).
   */
  videoSrc?: string;
}

export interface EchoMediaFile {
  id: string;
  src: string;
  name: string;
  mimeType: string;
  /** Set for the movie half of a Live Photo pair. */
  motionGroupId?: string;
  /** Measured playback length when the file metadata carries it. */
  durationMs?: number;
  /** Measured pixel dimensions for a standalone movie. */
  width?: number;
  height?: number;
}

/** Where a standalone clip was when its card handed over to the viewer. */
export interface EchoVideoPlayback {
  currentTime: number;
  playing: boolean;
}

export interface EchoDocument {
  id: string;
  href: string;
  name: string;
  mimeType: string;
  size: number;
}

export interface EchoAttachmentPlan {
  images: EchoImage[];
  audio: EchoMediaFile[];
  video: EchoMediaFile[];
  documents: EchoDocument[];
  /** Images, audio, or video — the blocks that get a media presentation. */
  hasMedia: boolean;
}

export type EchoBlock =
  | { kind: "markdown"; source: string }
  | { kind: "attachments"; plan: EchoAttachmentPlan };

export interface EchoAuthor {
  id: string;
  username: string;
  displayName: string;
  /** Empty means the author has no avatar; render the instance mark instead. */
  avatarUrl: string;
}

export interface EchoView {
  id: string;
  author: EchoAuthor;
  kind: EchoKind;
  title: string;
  status: EchoStatus;
  publishedTime: string;
  updateTime: string;
  coverUrl: string;
  content: string;
  createTime: string;
  visibility: EchoVisibility;
  isPrivate: boolean;
  tags: EchoTagRef[];
  reactions: EchoReaction[];
  likes: EchoLikes;
  /** Replies the thread holds, computed by the server on read. */
  commentCount: number;
  blocks: EchoBlock[];
  extension: EchoExtensionView | null;
  wordCount: number;
  /** Plain-text preview derived from an Article body; empty for an Echo. */
  excerpt: string;
  /** Estimated minutes to read the body; at least one. */
  readingMinutes: number;
}
