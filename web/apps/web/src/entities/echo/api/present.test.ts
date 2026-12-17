import type { Echo } from "@ech0/api-client";
import { describe, expect, it } from "vite-plus/test";
import { presentEcho } from "./present";

function echo(overrides: Partial<Echo> = {}): Echo {
  return {
    id: "echo-1",
    authorId: "user-1",
    authorUsername: "ada",
    authorNickname: "",
    content: "hello",
    layout: "waterfall",
    visibility: "public",
    attachments: [
      {
        position: 0,
        file: {
          id: "file-1",
          label: "pic.jpg",
          mimeType: "image/jpeg",
          version: "2",
          meta: { image: { width: 100, height: 50 } },
        },
      },
    ],
    tags: [{ id: "tag-1", label: "news" }],
    extension: {
      type: "website",
      schemaVersion: 1,
      payload: { title: "Ech0", site: "https://example.com" },
    },
    reactions: [{ reaction: "like", emoji: "👍", count: 2, reacted: true }],
    createTime: "2026-01-01T00:00:00Z",
    ...overrides,
  } as Echo;
}

describe("presentEcho", () => {
  it("resolves the presentation shape, URLs, and block order", () => {
    const view = presentEcho(echo());

    expect(view.author.displayName).toBe("ada");
    expect(view.isPrivate).toBe(false);
    expect(view.tags).toEqual([{ id: "tag-1", label: "news" }]);
    expect(view.reactions).toEqual([{ key: "like", emoji: "👍", count: 2, reacted: true }]);
    expect(view.blocks.map((block) => block.kind)).toEqual(["markdown", "attachments"]);
    expect(view.extension).toEqual({
      type: "website",
      payload: { title: "Ech0", site: "https://example.com" },
    });
    expect(view.wordCount).toBe(1);

    const attachments = view.blocks[1];
    if (attachments?.kind !== "attachments") throw new Error("expected attachments");
    expect(attachments.plan.images[0]?.src).toBe("/files/file-1/content?v=2");
    expect(attachments.plan.images[0]?.width).toBe(100);
  });

  it("prefixes peer-local files with the peer origin", () => {
    const view = presentEcho(echo(), { origin: "https://peer.example/" });
    const attachments = view.blocks[1];
    if (attachments?.kind !== "attachments") throw new Error("expected attachments");
    expect(attachments.plan.images[0]?.src).toBe("https://peer.example/files/file-1/content?v=2");
  });

  it("falls back to the username when the nickname is empty", () => {
    expect(presentEcho(echo({ authorNickname: "" })).author.displayName).toBe("ada");
    expect(presentEcho(echo({ authorNickname: "Ada L." })).author.displayName).toBe("Ada L.");
  });

  it("resolves the author avatar through the file content URL", () => {
    const view = presentEcho(echo({ authorAvatarFileId: "file-avatar" }));
    expect(view.author.avatarUrl).toBe("/files/file-avatar/content");
  });

  it("prefixes a peer author avatar with the peer origin", () => {
    const view = presentEcho(echo({ authorAvatarFileId: "file-avatar" }), {
      origin: "https://peer.example/",
    });
    expect(view.author.avatarUrl).toBe("https://peer.example/files/file-avatar/content");
  });

  it("leaves the author avatar empty when the author has none", () => {
    expect(presentEcho(echo()).author.avatarUrl).toBe("");
  });

  it("derives an Article excerpt and reading time", () => {
    const view = presentEcho(
      echo({
        kind: "article",
        title: "Title",
        content: "# Heading\n\nBody **text** with ![cover](a.png).",
      }),
    );

    expect(view.excerpt).toBe("Heading Body text with .");
    expect(view.readingMinutes).toBe(1);
  });

  it("leaves the excerpt empty for an Echo", () => {
    expect(presentEcho(echo({ kind: "echo", content: "**bold** stays literal" })).excerpt).toBe(
      "",
    );
  });

  it("resolves Article references without resurfacing inline or stale images", () => {
    const view = presentEcho(
      echo({
        kind: "article",
        title: "Title",
        content: "Body\n\n![inline](ech0://file/file-inline)",
        attachments: [
          {
            position: 0,
            isCover: true,
            file: {
              id: "file-cover",
              label: "cover.jpg",
              mimeType: "image/jpeg",
            },
          },
          {
            position: 1,
            isCover: false,
            file: {
              id: "file-inline",
              label: "inline.jpg",
              mimeType: "image/jpeg",
            },
          },
          {
            position: 2,
            isCover: false,
            file: {
              id: "file-stale",
              label: "stale.jpg",
              mimeType: "image/jpeg",
            },
          },
        ],
      }),
    );

    expect(view.content).toBe("Body\n\n![inline](/files/file-inline/content)");
    expect(view.coverUrl).toBe("/files/file-cover/content");
    expect(view.blocks.map((block) => block.kind)).toEqual(["markdown"]);
  });

  it("keeps unreferenced non-image Article attachments", () => {
    const view = presentEcho(
      echo({
        kind: "article",
        content: "Body",
        attachments: [
          {
            position: 0,
            isCover: false,
            file: {
              id: "file-pdf",
              label: "notes.pdf",
              mimeType: "application/pdf",
            },
          },
        ],
      }),
    );

    expect(view.blocks.map((block) => block.kind)).toEqual(["markdown", "attachments"]);
  });
});
