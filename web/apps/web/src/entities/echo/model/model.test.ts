import { describe, expect, it } from "vite-plus/test";
import { parseEchoExtension } from "./extension";
import { buildEchoBlocks, resolveMediaPlan, type AttachmentLike } from "./media";
import { countWords } from "./word-count";

function attachment(id: string, position: number, file: AttachmentLike["file"]): AttachmentLike {
  return { position, file: { id, ...file } };
}

const href = (file: { id?: string }) => `/files/${file.id ?? ""}/content`;

const images: AttachmentLike[] = [
  attachment("b", 2, { label: "second", meta: { image: { width: 800, height: 600 } } }),
  attachment("a", 1, { label: "first", meta: { image: { width: 400, height: 400 } } }),
];

describe("resolveMediaPlan", () => {
  it("keeps attachment order and groups by category", () => {
    const plan = resolveMediaPlan(
      [
        attachment("doc", 3, { label: "notes.pdf", mimeType: "application/pdf", sizeBytes: "12" }),
        ...images,
        attachment("clip", 4, { label: "clip.mp4", meta: { video: {} } }),
      ],
      href,
    );

    expect(plan.images.map((image) => image.id)).toEqual(["a", "b"]);
    expect(plan.images[0]?.width).toBe(400);
    expect(plan.video.map((video) => video.id)).toEqual(["clip"]);
    expect(plan.documents.map((document) => document.id)).toEqual(["doc"]);
    expect(plan.hasMedia).toBe(true);
  });

  it("marks a motion image as a live photo", () => {
    const plan = resolveMediaPlan(
      [attachment("live", 1, { meta: { image: { width: 1, height: 1, motion: {} } } })],
      href,
    );
    expect(plan.images[0]?.livePhoto).toBe(true);
  });

  it("links the halves of a Live Photo pair by group id", () => {
    const plan = resolveMediaPlan(
      [
        attachment("still", 1, {
          meta: {
            image: {
              width: 4,
              height: 3,
              motion: { family: "pair", role: "still", groupId: "g1" },
            },
          },
        }),
        attachment("movie", 2, {
          mimeType: "video/quicktime",
          meta: { video: { motion: { family: "pair", role: "video", groupId: "g1" } } },
        }),
        attachment("single", 3, {
          meta: {
            image: {
              width: 1,
              height: 1,
              motion: { family: "single", role: "motion", group_id: "g2" },
            },
          },
        }),
      ],
      href,
    );

    expect(plan.images[0]?.livePhotoGroupId).toBe("g1");
    expect(plan.images[0]?.videoSrc).toBe("/files/movie/content");
    expect(plan.video[0]?.motionGroupId).toBe("g1");
    expect(plan.images[1]?.livePhotoGroupId).toBe("g2");
    expect(plan.images[1]?.videoSrc).toBe("/files/single/content?motion=true");
    expect(plan.video).toHaveLength(1);
  });

  it("resolves a paired clip before its still and leaves a half pair without a clip", () => {
    const plan = resolveMediaPlan(
      [
        attachment("movie", 1, {
          mimeType: "video/quicktime",
          meta: { video: { motion: { family: "pair", role: "video", groupId: "g1" } } },
        }),
        attachment("still", 2, {
          meta: {
            image: { motion: { family: "pair", role: "still", groupId: "g1" } },
          },
        }),
        attachment("orphan", 3, {
          meta: {
            image: { motion: { family: "pair", role: "still", groupId: "missing" } },
          },
        }),
      ],
      href,
    );

    expect(plan.images[0]?.videoSrc).toBe("/files/movie/content");
    expect(plan.images[1]?.videoSrc).toBeUndefined();
    expect(plan.video[0]?.motionGroupId).toBe("g1");
  });

  it("suppresses media when the author hid it, but keeps documents", () => {
    const plan = resolveMediaPlan(
      [...images, attachment("doc", 3, { label: "notes.pdf", mimeType: "application/pdf" })],
      href,
      true,
    );
    expect(plan.images).toHaveLength(0);
    expect(plan.documents).toHaveLength(1);
    expect(plan.hasMedia).toBe(false);
  });
});

describe("buildEchoBlocks", () => {
  const plan = resolveMediaPlan(images, href);

  it("keeps the body before media", () => {
    const blocks = buildEchoBlocks("body", plan);
    expect(blocks.map((block) => block.kind)).toEqual(["markdown", "attachments"]);
  });

  it("drops an attachment-only block when there is no body and no media", () => {
    const empty = resolveMediaPlan([], href);
    expect(buildEchoBlocks("", empty)).toEqual([]);
  });
});

describe("parseEchoExtension", () => {
  it("accepts a known payload", () => {
    expect(
      parseEchoExtension({
        type: "website",
        schemaVersion: 1,
        payload: { title: "Ech0", site: "https://example.com" },
      }),
    ).toEqual({
      type: "website",
      payload: { title: "Ech0", site: "https://example.com" },
    });
  });

  it("rejects an unknown type, an unsupported version, and a broken payload", () => {
    expect(parseEchoExtension({ type: "unknown", payload: {} })).toBeNull();
    expect(
      parseEchoExtension({ type: "website", schemaVersion: 2, payload: { title: "", site: "" } }),
    ).toBeNull();
    expect(
      parseEchoExtension({ type: "website", payload: { title: "missing site", site: "" } }),
    ).toBeNull();
    expect(parseEchoExtension(null)).toBeNull();
  });
});

describe("countWords", () => {
  it("counts CJK characters and Latin words after stripping Markdown", () => {
    expect(countWords("hello **world**")).toBe(2);
    expect(countWords("你好世界")).toBe(4);
    expect(countWords("```ts\nconst x = 1\n```\nbody")).toBe(1);
    expect(countWords("")).toBe(0);
  });
});
