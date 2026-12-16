import { describe, expect, it } from "vite-plus/test";
import type { Comment } from "@ech0/api-client";
import { buildCommentThread, countVisibleComments, flattenCommentThreads } from "./thread";

function comment(id: string, extra: Partial<Comment> = {}): Comment {
  return {
    id,
    echoId: "echo-1",
    authorName: id,
    content: `content ${id}`,
    createTime: "2026-01-01T00:00:00Z",
    ...extra,
  } as Comment;
}

describe("buildCommentThread", () => {
  it("groups nested descendants under the top-level root and orders them chronologically", () => {
    const threads = buildCommentThread([
      comment("root", { createTime: "2026-01-01T00:00:00Z" }),
      comment("reply-2", {
        parentId: "reply-1",
        createTime: "2026-01-01T00:00:03Z",
      }),
      comment("reply-1", {
        parentId: "root",
        createTime: "2026-01-01T00:00:02Z",
      }),
      comment("reply-0", {
        parentId: "root",
        createTime: "2026-01-01T00:00:01Z",
      }),
    ]);

    expect(threads).toHaveLength(1);
    expect(threads[0]?.root.id).toBe("root");
    expect(threads[0]?.replies.map((reply) => reply.comment.id)).toEqual([
      "reply-0",
      "reply-1",
      "reply-2",
    ]);
    expect(threads[0]?.replies[2]?.replyToName).toBe("reply-1");
    expect(threads[0]?.replies[1]?.replyToName).toBeUndefined();
    expect(countVisibleComments(threads)).toBe(4);
    expect(flattenCommentThreads(threads).map((item) => item.id)).toEqual([
      "root",
      "reply-0",
      "reply-1",
      "reply-2",
    ]);
  });

  it("treats a comment with a missing parent as a root", () => {
    const threads = buildCommentThread([
      comment("orphan", { parentId: "missing" }),
      comment("root"),
      comment("child", { parentId: "root" }),
    ]);

    expect(threads.map((thread) => thread.root.id)).toEqual(["orphan", "root"]);
    expect(threads[1]?.replies[0]?.comment.id).toBe("child");
  });

  it("does not loop on cyclic parent links", () => {
    const threads = buildCommentThread([
      comment("a", { parentId: "b" }),
      comment("b", { parentId: "a" }),
    ]);

    expect(threads).toHaveLength(1);
    expect(countVisibleComments(threads)).toBe(2);
  });

  it("omits the reply target when the parent is deleted or unnamed", () => {
    const threads = buildCommentThread([
      comment("root"),
      comment("deleted-parent", { parentId: "root", deleted: true, content: "" }),
      comment("child", { parentId: "deleted-parent" }),
      comment("unnamed-parent", { parentId: "root", authorName: "" }),
      comment("child-2", { parentId: "unnamed-parent" }),
    ]);

    const replies = threads[0]?.replies ?? [];
    expect(replies.find((reply) => reply.comment.id === "child")?.replyToName).toBeUndefined();
    expect(replies.find((reply) => reply.comment.id === "child-2")?.replyToName).toBeUndefined();
  });

  it("ignores comments without an id", () => {
    const threads = buildCommentThread([
      { ...comment("ignored"), id: undefined } as unknown as Comment,
      comment("root"),
    ]);

    expect(flattenCommentThreads(threads).map((item) => item.id)).toEqual(["root"]);
  });
});
