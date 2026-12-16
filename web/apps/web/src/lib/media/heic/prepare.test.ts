import { describe, expect, it, vi } from "vite-plus/test";
import { needsHeicPreparation, prepareImageSources } from "./prepare";
import { abortError, type HeicTranscoder } from "./types";
import { jpegName } from "./wasmTranscoder";

const heic = new File(["heic-bytes"], "IMG_0001.HEIC", { type: "" });
const jpeg = new File(["jpeg-bytes"], "photo.jpg", { type: "image/jpeg" });
const png = new File(["png-bytes"], "photo.png", { type: "image/png" });

describe("prepareImageSources", () => {
  it("converts HEIC in place and leaves other images alone", async () => {
    const output = new File(["jpeg-output"], "IMG_0001.jpg", { type: "image/jpeg" });
    const transcode = vi.fn(async () => ({ file: output, converted: true, width: 10, height: 10 }));
    const transcoder: HeicTranscoder = { transcode };

    const prepared = await prepareImageSources([jpeg, heic, png], { transcoder });

    expect(prepared).toEqual([jpeg, output, png]);
    expect(prepared[0]).toBe(jpeg);
    expect(prepared[2]).toBe(png);
    expect(transcode).toHaveBeenCalledTimes(1);
    expect(needsHeicPreparation([jpeg, heic])).toBe(true);
    expect(needsHeicPreparation([jpeg, png])).toBe(false);
  });

  it("falls back to the original file when conversion fails", async () => {
    const transcode = vi.fn(async () => {
      throw new Error("decoder failed");
    });
    const prepared = await prepareImageSources([heic], { transcoder: { transcode } });
    expect(prepared).toEqual([heic]);
    expect(prepared[0]).toBe(heic);
  });

  it("stops on abort instead of falling back to the original", async () => {
    const controller = new AbortController();
    const transcode = vi.fn(async () => {
      controller.abort();
      throw abortError();
    });
    await expect(
      prepareImageSources([heic], { transcoder: { transcode }, signal: controller.signal }),
    ).rejects.toMatchObject({ name: "AbortError" });
  });

  it("does not start work when already aborted", async () => {
    const controller = new AbortController();
    controller.abort();
    const transcode = vi.fn(async () => ({ file: heic, converted: false }));
    await expect(
      prepareImageSources([heic], { transcoder: { transcode }, signal: controller.signal }),
    ).rejects.toMatchObject({ name: "AbortError" });
    expect(transcode).not.toHaveBeenCalled();
  });

  it("renames converted files to .jpg", () => {
    expect(jpegName("IMG_0001.HEIC")).toBe("IMG_0001.jpg");
    expect(jpegName("clip.heif")).toBe("clip.jpg");
    expect(jpegName("photo")).toBe("photo.jpg");
  });
});
