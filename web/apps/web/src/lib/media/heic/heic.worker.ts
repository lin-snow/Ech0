// Converts one HEIC still to JPEG away from the main thread. The client
// terminates this worker to cancel, so no cancellation message is needed.
import wasmUrl from "libheif-js/libheif-wasm/libheif.wasm?url";
import type { HeifDecoder, LibHeif } from "libheif-js/libheif-wasm/libheif.js";
import { sniffHeic } from "./detect";
import { extractHeicMetadata, injectJpegMetadata } from "./metadata";
import type { HeicWorkerRequest, HeicWorkerResponse } from "./protocol";

const MAX_PIXELS = 32_000_000;
const JPEG_QUALITY = 0.9;

const ctx = self as unknown as Worker;

let decoderPromise: Promise<HeifDecoder> | null = null;

async function getDecoder(): Promise<HeifDecoder> {
  if (!decoderPromise) {
    decoderPromise = (async () => {
      const [{ default: init }, wasmBinary] = await Promise.all([
        import("libheif-js/libheif-wasm/libheif.js"),
        fetch(wasmUrl).then(async (response) => {
          if (!response.ok) throw new Error(`heic: failed to load decoder (${response.status})`);
          return response.arrayBuffer();
        }),
      ]);
      const libheif: LibHeif = await init({ wasmBinary });
      if (!libheif?.HeifDecoder) throw new Error("heic: decoder unavailable");
      return new libheif.HeifDecoder();
    })();
    decoderPromise.catch(() => {
      decoderPromise = null;
    });
  }
  return decoderPromise;
}

function decodePixels(decoder: HeifDecoder, bytes: Uint8Array): Promise<{ width: number; height: number; imageData: ImageData }> {
  const images = decoder.decode(bytes);
  const primary = images.find((image) => image.is_primary()) ?? images[0];
  if (!primary) throw new Error("heic: no decodable image");

  const width = primary.get_width();
  const height = primary.get_height();
  if (!(width > 0 && height > 0)) {
    primary.free();
    throw new Error("heic: image has no dimensions");
  }
  if (width * height > MAX_PIXELS) {
    primary.free();
    throw new Error("heic: image exceeds the conversion limit");
  }

  const imageData = new ImageData(new Uint8ClampedArray(width * height * 4), width, height);
  return new Promise((resolve, reject) => {
    primary.display(imageData, (result) => {
      primary.free();
      for (const image of images) {
        if (image !== primary) image.free();
      }
      if (!result) reject(new Error("heic: pixel decode failed"));
      else resolve({ width, height, imageData });
    });
  });
}

async function transcode(buffer: ArrayBuffer): Promise<
  | { ok: true; converted: false; reason: "not-heic" | "motion" }
  | { ok: true; converted: true; buffer: ArrayBuffer; width: number; height: number }
> {
  const bytes = new Uint8Array(buffer);
  if (!sniffHeic(bytes)) return { ok: true, converted: false, reason: "not-heic" };

  const metadata = extractHeicMetadata(bytes);
  if (metadata.declaresMotion) return { ok: true, converted: false, reason: "motion" };

  const decoder = await getDecoder();
  const { width, height, imageData } = await decodePixels(decoder, bytes);

  const canvas = new OffscreenCanvas(width, height);
  const canvasContext = canvas.getContext("2d");
  if (!canvasContext) throw new Error("heic: 2D canvas unavailable");
  canvasContext.putImageData(imageData, 0, 0);
  const blob = await canvas.convertToBlob({ type: "image/jpeg", quality: JPEG_QUALITY });
  const jpeg = new Uint8Array(await blob.arrayBuffer());
  const output = injectJpegMetadata(jpeg, metadata);
  return {
    ok: true,
    converted: true,
    buffer: output.buffer as ArrayBuffer,
    width,
    height,
  };
}

ctx.onmessage = (event: MessageEvent<HeicWorkerRequest>) => {
  const { id, buffer } = event.data;
  void (async () => {
    try {
      const result = await transcode(buffer);
      const message = { id, ...result } as HeicWorkerResponse;
      if (message.ok && message.converted) ctx.postMessage(message, [message.buffer]);
      else ctx.postMessage(message);
    } catch (error) {
      const message: HeicWorkerResponse = {
        id,
        ok: false,
        error: error instanceof Error ? error.message : "heic: conversion failed",
      };
      ctx.postMessage(message);
    }
  })();
};
