import { describe, expect, it } from "vite-plus/test";
import type { ComposerAttachment } from "./draft";
import { publishBlocker, rejectionOf } from "./draft";

const heic = new File([], "IMG_0001.HEIC", { type: "" });
const mov = new File([], "IMG_0001.MOV", { type: "video/quicktime" });
const txt = new File([], "notes.txt", { type: "text/plain" });

function attachment(status: ComposerAttachment["status"]): ComposerAttachment {
  return {
    id: "row",
    kind: "image",
    name: "IMG_0001.HEIC",
    size: 1,
    status,
    progress: 0,
    previewFileId: null,
    parts: [],
    sources: [heic],
  };
}

describe("composer attachment model", () => {
  it("accepts HEIC with an empty picker MIME type", () => {
    expect(rejectionOf([], "image", [heic])).toBeNull();
    expect(rejectionOf([], "live", [heic, mov], "apple")).toBeNull();
    expect(rejectionOf([], "live", [heic], "android")).toBeNull();
    expect(rejectionOf([], "image", [txt])).toBe("type");
  });

  it("rejects more files than a single-asset slot allows", () => {
    const video = new File([], "clip.mp4", { type: "video/mp4" });
    expect(rejectionOf([], "video", [video, video])).toBe("single");
  });

  it("blocks publishing while an image is being prepared", () => {
    expect(
      publishBlocker({
        content: "",
        attachments: [attachment("preparing")],
        tags: [],
        visibility: "public",
        extension: null,
      }),
    ).toBe("preparing");
  });
});
