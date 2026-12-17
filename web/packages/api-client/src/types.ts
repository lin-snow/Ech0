import type { Present, Schema } from "@ech0/api-contract";

export type Attachment = Present<Schema<"Attachment">>;

export type TagRef = Present<Schema<"TagRef">>;

export type Echo = Omit<Present<Schema<"Echo">>, "extension" | "attachments" | "tags"> & {
  attachments: Attachment[];
  tags: TagRef[];
  extension?: EchoExtensionDraft | null;
};

export type EchoRequest = Schema<"Echo">;
export type EchoInput = Present<Schema<"Echo">>;
export type EchoExtensionInput = Present<Schema<"EchoExtension">>;
export interface AttachmentInput {
  fileId: string;
  position?: number;
  isCover?: boolean;
}

export type Tag = Present<Schema<"Tag">>;

export type ReactionCount = Present<Schema<"ReactionCount">>;
export type ReactionEmoji = Present<Schema<"ReactionEmoji">>;
export type EchoVisibilityFilter = "all" | "public" | "protected" | "private";
/** Like is binary and has its own endpoint, so it is not a reaction key. */
export type ReactionKey =
  | "haha"
  | "wow"
  | "sad"
  | "cry"
  | "party"
  | "full_moon"
  | "new_moon"
  | "fire"
  | "mind_blown"
  | "melon"
  | "dead"
  | "think"
  | "eyes"
  | "clown";
export type Layout = "waterfall" | "grid" | "horizontal" | "carousel" | "stack" | "none";
export type DateInput = string | number | Date;

/** Cursor keys the backend accepts. Published listings sort by publish time;
 *  the author's draft listing always sorts by last update. */
export type EchoSortKey = "published_at" | "updated_at" | "create_time";

export type EchoKind = "echo" | "article";
export type EchoStatus = "draft" | "published";

/**
 * Client-side filters. Everything the wire accepts lives here; the rest is the
 * compact, typed surface components prefer over AIP names.
 */
export interface EchoQuery {
  pageSize?: number;
  pageToken?: string;
  search?: string;
  tagIds?: string[];
  sortBy?: EchoSortKey;
  sortOrder?: "asc" | "desc";
  dateFrom?: DateInput;
  dateTo?: DateInput;
  visibility?: EchoVisibilityFilter;
  mine?: boolean;
  authorUsername?: string;
  kind?: EchoKind;
  status?: EchoStatus;
}

export interface EchoDraft {
  kind: EchoKind;
  title?: string;
  content: string;
  attachments?: AttachmentInput[];
  layout?: Layout;
  visibility?: Visibility;
  extension?: EchoExtensionDraft;
  tagIds?: string[];
  createTime?: DateInput;
}

/** The typed rich card the client attaches to an Echo. Payload stays client-owned. */
export type EchoExtensionDraft =
  | { type: "music"; payload: { url: string } }
  | { type: "video"; payload: { videoId: string } }
  | { type: "github_project"; payload: { repoUrl: string } }
  | { type: "website"; payload: { title: string; site: string } }
  | {
      type: "location";
      payload: { placeholder: string; latitude: number; longitude: number };
    }
  | {
      type: "tweet";
      payload: { url: string; username: string; statusId: string };
    };

export type User = Present<Schema<"User">>;

/** The public profile fields a like list exposes for one member. */
export interface EchoLikeUser {
  id: string;
  username: string;
  nickname: string;
  avatarFileId: string;
}

/** One member in an Echo's like list. */
export interface EchoLike {
  user: EchoLikeUser;
  likedTime: string;
}

/** One page of member likes plus the anonymous Visitor remainder. */
export interface EchoLikePage {
  actors: EchoLike[];
  visitorCount: number;
  nextPageToken: string;
}

export type Session = Omit<Present<Schema<"Session">>, "user"> & { user: User };
export type SessionUser = User;
export type Credential = Present<Schema<"Credential">>;
export type CaptchaPolicy = Schema<"CaptchaPolicy">;
export type OAuthProvider = Present<Schema<"OAuthProvider">>;
export type AuthMethods = Schema<"AuthMethods">;

export type Role = "owner" | "admin" | "member";
export type UserStatus = "active" | "disabled";
export type Visibility = "public" | "protected" | "private";

export interface Ech0File {
  id: string;
  kind: "managed" | "linked";
  name: string;
  alt: string;
  size: number;
  contentType: string;
  url: string;
  etag: string;
  createTime: string;
  updateTime?: string;
  status?: string;
  version?: string;
  meta?: FileMeta;
}
export type StoredFile = Ech0File;

/** One mountable storage backend, as the settings API describes it. */
export interface StorageMount {
  id: string;
  type: string;
  label: string;
  enabled: boolean;
  ready: boolean;
  maxObjectSize: number;
}

export type Webhook = Present<Schema<"Webhook">>;
export type Comment = Present<Schema<"Comment">>;

export type NotificationCategory = "comment" | "like" | "account" | "security" | "system";
export type NotificationChannel = "email" | "push" | "sms";

export interface CommentCreatedNotification {
  commentId: string;
  echoId: string;
  author: string;
  content: string;
}

export interface CommentModeratedNotification {
  commentId: string;
  echoId: string;
  status: string;
}

export interface EchoLikedNotification {
  echoId: string;
  /** Display name of the member who liked the Echo. */
  actor: string;
  excerpt: string;
}

/**
 * The inbox item. Both payload variants are optional because the wire oneof
 * carries exactly one, and an unknown kind carries neither.
 */
export interface Notification {
  id: string;
  kind: string;
  category: NotificationCategory;
  actorId?: string;
  subjectType: string;
  subjectId: string;
  createTime: string;
  readTime?: string;
  commentCreated?: CommentCreatedNotification;
  commentModerated?: CommentModeratedNotification;
  echoLiked?: EchoLikedNotification;
}

export interface NotificationPreference {
  category: NotificationCategory;
  channel: NotificationChannel;
  enabled: boolean;
  overridden: boolean;
  /** The instance policy floor; a preference can only narrow it. */
  siteEnabled: boolean;
}
export type CommentForm = Present<Schema<"CommentForm">> & {
  minSubmitMs: number;
  maxAgeSeconds: number;
};
export type CommentStatus = "pending" | "approved" | "rejected";
export type BatchCommentAction = "approve" | "reject" | "delete";
export type PublicSettings = Present<Schema<"PublicSettings">>;
export type Instance = Present<Schema<"Instance">>;

/** A settings group: revision metadata plus an untyped payload object. */
export type Setting = Omit<Present<Schema<"Setting">>, "payload"> & {
  payload: unknown;
};

export type MetaKind = "image" | "video" | "audio" | "document";

export type FileMeta = Schema<"FileMeta">;
export type ImageMeta = Schema<"ImageMeta">;
export type ExifMeta = Schema<"ExifMeta">;
export type VideoMeta = Schema<"VideoMeta">;
export type AudioMeta = Schema<"AudioMeta">;
export type DocumentMeta = Schema<"DocumentMeta">;
export type MotionMeta = Schema<"MotionMeta">;

export type LivePhotoFamily = "apple" | "android";
export type MotionRole = "motion" | "still" | "video";

export interface LivePhotoMotion {
  family: "pair" | "single";
  role: MotionRole;
  groupId?: string;
  presentationTimestampUs?: number;
  videoOffset?: number;
  videoLength?: number;
  videoFormat?: string;
}

export interface LivePhotoFile {
  fileId: string;
  role: MotionRole;
  motion: LivePhotoMotion;
}

export interface LivePhotoVerdict {
  detected: boolean;
  family: LivePhotoFamily;
  reason?: "no_embedded_video" | "identifier_mismatch" | "missing_identifier" | "wrong_kind";
  groupId?: string;
  files?: LivePhotoFile[];
}

/**
 * What the uploader measured, stored as JSON in `file_metadata.payload`. Keys
 * are the entity's JSON tags (snake_case) because the upload endpoints decode
 * this payload with encoding/json, not protojson.
 */
export interface ExifMetaPayload {
  orientation?: number;
  captured_at?: string;
  captured_at_offset?: string;
  camera_make?: string;
  camera_model?: string;
  lens_model?: string;
  f_number?: number;
  exposure_time_s?: number;
  iso?: number;
  focal_length_mm?: number;
}

export interface ImageMetaPayload {
  width: number;
  height: number;
  format?: string;
  has_alpha?: boolean;
  color_space?: string;
  exif?: ExifMetaPayload;
}

export interface VideoMetaPayload {
  width?: number;
  height?: number;
  duration_ms?: number;
  codec?: string;
  frame_rate?: { numerator: number; denominator: number };
}

export interface AudioMetaPayload {
  duration_ms: number;
  codec?: string;
  sample_rate?: number;
  channels?: number;
}

export interface DocumentMetaPayload {
  format: string;
  page_count?: number;
  title?: string;
  author?: string;
  word_count?: number;
  is_encrypted?: boolean;
}

export interface FileMetaPayload {
  kind: MetaKind;
  payload: ImageMetaPayload | VideoMetaPayload | AudioMetaPayload | DocumentMetaPayload;
}

/** Cursor request for Echo, File and User collections. */
export interface PageQuery {
  pageSize?: number;
  pageToken?: string;
}

/** Settings value shapes mirror the Go structs' JSON tags exactly (snake_case). */
export interface SystemSettings {
  siteTitle: string;
  serverName: string;
  serverUrl: string;
  logoFileId: string;
  allowRegister: boolean;
  locale: string;
  icp: string;
  footer: string;
  customCss: string;
  customJs: string;
  privacyPolicy: string;
  showPrivacyFooter: boolean;
}

export interface S3Settings {
  enabled: boolean;
  endpoint: string;
  region: string;
  bucket: string;
  accessKey: string;
  secretKey: string;
  useSsl: boolean;
  forcePathStyle: boolean;
}

/** Where an upload lands when the request names no storage. */
export interface StorageSettings {
  default: "local" | "s3";
}

export interface OAuth2Settings {
  enabled: boolean;
  /** Create a member account on the first sign-in through an unlinked identity. */
  autoProvision: boolean;
  provider: string;
  clientId: string;
  clientSecret: string;
  authUrl: string;
  tokenUrl: string;
  userinfoUrl: string;
  redirectUrl: string;
  /** The backend stores scopes as one space-separated string. */
  scopes: string;
  isOidc: boolean;
  issuer: string;
  jwksUrl: string;
}

export interface PasskeySettings {
  enabled: boolean;
  rpDisplayName: string;
  rpId: string;
  /** The backend stores origins as one comma-separated string. */
  rpOrigins: string;
}

export interface CaptchaSettings {
  enabled: boolean;
  protectLogin: boolean;
  protectRegister: boolean;
  protectComment: boolean;
  difficulty: number;
}

export interface CommentSettings {
  enabled: boolean;
  requireApproval: boolean;
}

/** Site-wide notification policy. Per-user overrides live in notification preferences. */
export interface NotificationSettings {
  inAppEnabled: boolean;
  emailEnabled: boolean;
  emailComment: boolean;
}

/** Outbound SMTP transport, independent of any feature that sends mail. */
export interface MailSettings {
  enabled: boolean;
  host: string;
  port: number;
  username: string;
  password: string;
  from: string;
  fromName: string;
  // The known values are documentation; the API accepts other values too.
  // eslint-disable-next-line typescript/no-redundant-type-constituents
  tls: "mandatory" | "opportunistic" | string;
  timeoutSeconds: number;
}

export interface BackupSettings {
  enabled: boolean;
  cron: string;
  retention: number;
  target: string;
}

export interface EgressSettings {
  mode: "inherit" | "direct" | "proxy";
  url: string;
  username: string;
  password: string;
  noProxy: string;
  bypassPrivate: boolean;
}

export type ProxyPolicy = Present<Schema<"ProxyPolicy">>;

export type SettingKey =
  | "setting.system"
  | "setting.storage"
  | "setting.s3"
  | "setting.auth.oauth2"
  | "setting.auth.passkey"
  | "setting.auth.captcha"
  | "setting.comment"
  | "setting.egress"
  | "setting.backup"
  | "setting.mail"
  | "setting.notification";

export interface SettingsValueMap {
  "setting.system": SystemSettings;
  "setting.storage": StorageSettings;
  "setting.s3": S3Settings;
  "setting.auth.oauth2": OAuth2Settings;
  "setting.auth.passkey": PasskeySettings;
  "setting.auth.captcha": CaptchaSettings;
  "setting.comment": CommentSettings;
  "setting.egress": EgressSettings;
  "setting.backup": BackupSettings;
  "setting.mail": MailSettings;
  "setting.notification": NotificationSettings;
}

export type ConnectPeer = Present<Schema<"ConnectPeer">>;
export type ConnectPeerRef = Present<Schema<"ConnectPeerRef">>;
export type ConnectProfile = Present<Schema<"ConnectProfile">>;
export type ConnectPeerError = Present<Schema<"ConnectPeerError">>;

export interface ConnectFeedItem {
  origin: ConnectPeerRef;
  echo: Echo;
  remoteUrl: string;
}
