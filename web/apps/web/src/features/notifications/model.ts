import type { Notification } from "@ech0/api-client";

/** The two server-side streams; the cursor is bound to one of them. */
export type InboxFilter = "all" | "unread";

export type NotificationKind = "comment.created" | "comment.moderated" | "echo.liked" | "unknown";

/** Collapse the catalog onto the variants the inbox knows how to draw. */
export function notificationKind(kind: string): NotificationKind {
  switch (kind) {
    case "comment.created":
    case "comment.moderated":
    case "echo.liked":
      return kind;
    default:
      return "unknown";
  }
}

export type NotificationHeadlineKey =
  | "notifications.kinds.commentCreated.byAuthor"
  | "notifications.kinds.commentCreated.anonymous"
  | "notifications.kinds.commentModerated.approved"
  | "notifications.kinds.commentModerated.rejected"
  | "notifications.kinds.commentModerated.updated"
  | "notifications.kinds.echoLiked.byActor"
  | "notifications.kinds.echoLiked.anonymous"
  | "notifications.kinds.unknown";

/**
 * A headline is a key plus the values that key interpolates. Keeping the two
 * interpolating variants in their own shape lets the view call `t` with the
 * exact literal key instead of a union that i18next cannot type.
 */
export type NotificationHeadline =
  | { key: "notifications.kinds.commentCreated.byAuthor"; values: { author: string } }
  | { key: "notifications.kinds.echoLiked.byActor"; values: { actor: string } }
  | {
      key: Exclude<
        NotificationHeadlineKey,
        "notifications.kinds.commentCreated.byAuthor" | "notifications.kinds.echoLiked.byActor"
      >;
    };

/**
 * The sentence a row renders. Projections are optional on the wire, so every
 * variant has a fallback that still describes the fact without the detail.
 */
export function notificationHeadline(item: Notification): NotificationHeadline {
  switch (notificationKind(item.kind)) {
    case "comment.created": {
      const author = item.commentCreated?.author.trim();
      return author
        ? { key: "notifications.kinds.commentCreated.byAuthor", values: { author } }
        : { key: "notifications.kinds.commentCreated.anonymous" };
    }
    case "comment.moderated": {
      switch (item.commentModerated?.status) {
        case "approved":
          return { key: "notifications.kinds.commentModerated.approved" };
        case "rejected":
          return { key: "notifications.kinds.commentModerated.rejected" };
        default:
          return { key: "notifications.kinds.commentModerated.updated" };
      }
    }
    case "echo.liked": {
      const actor = item.echoLiked?.actor.trim();
      return actor
        ? { key: "notifications.kinds.echoLiked.byActor", values: { actor } }
        : { key: "notifications.kinds.echoLiked.anonymous" };
    }
    default:
      return { key: "notifications.kinds.unknown" };
  }
}

/**
 * The Echo a row opens. Comment payloads carry it explicitly; a like falls back
 * to the subject because older rows may predate the projection.
 */
export function notificationEchoId(item: Notification): string | undefined {
  const echoId =
    item.commentCreated?.echoId ||
    item.commentModerated?.echoId ||
    item.echoLiked?.echoId ||
    (item.subjectType === "echo" ? item.subjectId : "");
  return echoId || undefined;
}

/** The second line: the comment body or the liked Echo's excerpt. */
export function notificationExcerpt(item: Notification): string | undefined {
  const excerpt = (item.commentCreated?.content || item.echoLiked?.excerpt || "").trim();
  return excerpt || undefined;
}

/** A row is unread until the server stamps `readTime`. */
export function isUnread(item: Notification): boolean {
  return !item.readTime;
}
