import type { Notification } from "@ech0/api-client";
import { describe, expect, it } from "vite-plus/test";
import {
  isUnread,
  notificationEchoId,
  notificationExcerpt,
  notificationHeadline,
  notificationKind,
} from "./model";

function notification(overrides: Partial<Notification> = {}): Notification {
  return {
    id: "notification-1",
    kind: "comment.created",
    category: "comment",
    subjectType: "comment",
    subjectId: "comment-1",
    createTime: "2026-01-01T00:00:00Z",
    ...overrides,
  };
}

describe("notificationKind", () => {
  it("keeps the catalog kinds the inbox draws", () => {
    expect(notificationKind("comment.created")).toBe("comment.created");
    expect(notificationKind("comment.moderated")).toBe("comment.moderated");
    expect(notificationKind("echo.liked")).toBe("echo.liked");
  });

  it("collapses an unknown kind instead of throwing", () => {
    expect(notificationKind("security.login")).toBe("unknown");
    expect(notificationKind("")).toBe("unknown");
  });
});

describe("notificationHeadline", () => {
  it("names the commenter when the projection carries an author", () => {
    expect(
      notificationHeadline(
        notification({
          commentCreated: { commentId: "c1", echoId: "e1", author: "Lin", content: "Nice" },
        }),
      ),
    ).toEqual({ key: "notifications.kinds.commentCreated.byAuthor", values: { author: "Lin" } });
  });

  it("falls back to an anonymous sentence without a payload", () => {
    expect(notificationHeadline(notification())).toEqual({
      key: "notifications.kinds.commentCreated.anonymous",
    });
  });

  it("maps the moderation outcome and treats the rest as an update", () => {
    const base = notification({
      kind: "comment.moderated",
      commentModerated: { commentId: "c1", echoId: "e1", status: "approved" },
    });

    expect(notificationHeadline(base).key).toBe("notifications.kinds.commentModerated.approved");
    expect(
      notificationHeadline({
        ...base,
        commentModerated: { commentId: "c1", echoId: "e1", status: "rejected" },
      }).key,
    ).toBe("notifications.kinds.commentModerated.rejected");
    expect(
      notificationHeadline({
        ...base,
        commentModerated: { commentId: "c1", echoId: "e1", status: "pending" },
      }).key,
    ).toBe("notifications.kinds.commentModerated.updated");
  });

  it("names the liker when the like projection is present", () => {
    expect(
      notificationHeadline(
        notification({
          kind: "echo.liked",
          subjectType: "echo",
          subjectId: "e1",
          echoLiked: { echoId: "e1", actor: "Mia", excerpt: "A walk" },
        }),
      ),
    ).toEqual({ key: "notifications.kinds.echoLiked.byActor", values: { actor: "Mia" } });
  });

  it("renders a neutral sentence for an unknown kind", () => {
    expect(notificationHeadline(notification({ kind: "security.login" })).key).toBe(
      "notifications.kinds.unknown",
    );
  });
});

describe("notificationEchoId", () => {
  it("prefers the comment payload echo id", () => {
    expect(
      notificationEchoId(
        notification({
          commentCreated: { commentId: "c1", echoId: "e1", author: "Lin", content: "Nice" },
        }),
      ),
    ).toBe("e1");
  });

  it("falls back to the echo subject for a like without a projection", () => {
    expect(
      notificationEchoId(
        notification({ kind: "echo.liked", subjectType: "echo", subjectId: "e2" }),
      ),
    ).toBe("e2");
  });

  it("returns undefined when nothing points at an echo", () => {
    expect(notificationEchoId(notification({ subjectType: "comment", subjectId: "c1" }))).toBe(
      undefined,
    );
  });
});

describe("notificationExcerpt", () => {
  it("returns the comment body", () => {
    expect(
      notificationExcerpt(
        notification({
          commentCreated: { commentId: "c1", echoId: "e1", author: "Lin", content: " Nice " },
        }),
      ),
    ).toBe("Nice");
  });

  it("returns the liked echo excerpt", () => {
    expect(
      notificationExcerpt(
        notification({
          kind: "echo.liked",
          echoLiked: { echoId: "e1", actor: "Mia", excerpt: "A walk" },
        }),
      ),
    ).toBe("A walk");
  });

  it("omits blank excerpts", () => {
    expect(notificationExcerpt(notification())).toBe(undefined);
  });
});

describe("isUnread", () => {
  it("tracks readTime", () => {
    expect(isUnread(notification())).toBe(true);
    expect(isUnread(notification({ readTime: "2026-01-01T00:00:01Z" }))).toBe(false);
  });
});
