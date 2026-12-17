import type { Attachment } from "@ech0/api-client";
import { describe, expect, it } from "vite-plus/test";
import { toComposerAttachments } from "./fromEcho";

function attachment(
  position: number,
  file: NonNullable<Attachment["file"]>,
): Attachment {
  return { position, file, isCover: false };
}

describe("stored attachment conversion", () => {
  it("keeps the stored position order", () => {
    const rows = toComposerAttachments([
      attachment(2, { id: "b", label: "second.jpg", mimeType: "image/jpeg", sizeBytes: "20" }),
      attachment(1, { id: "a", label: "first.jpg", mimeType: "image/jpeg", sizeBytes: "10" }),
    ]);

    expect(rows.map((row) => row.id)).toEqual(["a", "b"]);
    expect(rows[0]).toMatchObject({
      kind: "image",
      name: "first.jpg",
      size: 10,
      previewFileId: "a",
      parts: [{ fileId: "a" }],
      persisted: true,
    });
  });

  it("folds an Apple Live Photo pair into one row", () => {
    const rows = toComposerAttachments([
      attachment(1, {
        id: "still",
        label: "IMG_0001.HEIC",
        mimeType: "image/heic",
        sizeBytes: "10",
        meta: { image: { motion: { family: "pair", role: "still", groupId: "g1" } } },
      }),
      attachment(2, {
        id: "clip",
        label: "IMG_0001.MOV",
        mimeType: "video/quicktime",
        sizeBytes: "5",
        meta: { video: { motion: { family: "pair", role: "video", groupId: "g1" } } },
      }),
    ]);

    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      id: "still",
      kind: "live",
      family: "apple",
      size: 15,
      parts: [
        { fileId: "still", role: "still" },
        { fileId: "clip", role: "video" },
      ],
    });
  });

  it("keeps an Android motion photo as a single live row", () => {
    const rows = toComposerAttachments([
      attachment(1, {
        id: "motion",
        label: "IMG_0002.jpg",
        mimeType: "image/jpeg",
        sizeBytes: "12",
        meta: { image: { motion: { family: "single", role: "still" } } },
      }),
    ]);

    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      kind: "live",
      family: "android",
      parts: [{ fileId: "motion", role: "still" }],
    });
  });
});
