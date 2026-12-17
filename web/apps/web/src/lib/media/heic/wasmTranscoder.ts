import type { HeicWorkerRequest, HeicWorkerResponse } from "./protocol";
import {
  abortError,
  type HeicTranscodeOptions,
  type HeicTranscodeResult,
  type HeicTranscoder,
} from "./types";

/** Normalize the upload name while leaving the base name untouched. */
export function jpegName(name: string): string {
  const base = name.replace(/\.(?:heic|heif)$/i, "");
  return `${base || "image"}.jpg`;
}

/**
 * Main-thread adapter for the HEIC worker. Transcodes are serialized because
 * the worker owns one wasm decoder and one decode buffer at a time.
 */
export class WasmHeicTranscoder implements HeicTranscoder {
  private worker: Worker | null = null;
  private tail: Promise<void> = Promise.resolve();
  private nextId = 0;

  transcode(file: File, options: HeicTranscodeOptions = {}): Promise<HeicTranscodeResult> {
    if (options.signal?.aborted) return Promise.reject(abortError());
    const run = () => this.run(file, options.signal);
    const result = this.tail.then(run, run);
    this.tail = result.then(
      () => undefined,
      () => undefined,
    );
    return result;
  }

  private async run(file: File, signal?: AbortSignal): Promise<HeicTranscodeResult> {
    if (signal?.aborted) throw abortError();
    const buffer = await file.arrayBuffer();
    if (signal?.aborted) throw abortError();
    return this.request(file, buffer, signal);
  }

  private request(file: File, buffer: ArrayBuffer, signal?: AbortSignal): Promise<HeicTranscodeResult> {
    return new Promise((resolve, reject) => {
      if (signal?.aborted) {
        reject(abortError());
        return;
      }
      let worker: Worker;
      try {
        worker = this.ensureWorker();
      } catch (error) {
        reject(error);
        return;
      }

      const id = ++this.nextId;
      let settled = false;
      const cleanup = () => {
        worker.removeEventListener("message", onMessage);
        worker.removeEventListener("error", onError);
        signal?.removeEventListener("abort", onAbort);
      };
      const finish = (fn: () => void) => {
        if (settled) return;
        settled = true;
        cleanup();
        fn();
      };
      const onMessage = (event: MessageEvent<HeicWorkerResponse>) => {
        const message = event.data;
        if (!message || message.id !== id) return;
        if (!message.ok) {
          this.resetWorker(worker);
          finish(() => reject(new Error(message.error || "heic: conversion failed")));
          return;
        }
        if (!message.converted) {
          finish(() => resolve({ file, converted: false, reason: message.reason }));
          return;
        }
        const converted = new File([message.buffer], jpegName(file.name), {
          type: "image/jpeg",
          lastModified: file.lastModified,
        });
        finish(() =>
          resolve({ file: converted, converted: true, width: message.width, height: message.height }),
        );
      };
      const onError = () => {
        this.resetWorker(worker);
        finish(() => reject(new Error("heic: conversion worker failed")));
      };
      const onAbort = () => {
        this.resetWorker(worker);
        finish(() => reject(abortError()));
      };

      worker.addEventListener("message", onMessage);
      worker.addEventListener("error", onError);
      signal?.addEventListener("abort", onAbort, { once: true });
      try {
        worker.postMessage({ id, buffer } satisfies HeicWorkerRequest, [buffer]);
      } catch (error) {
        this.resetWorker(worker);
        finish(() => reject(error));
      }
    });
  }

  private ensureWorker(): Worker {
    if (!this.worker) {
      if (typeof Worker === "undefined") throw new Error("heic: workers are unavailable");
      this.worker = new Worker(new URL("./heic.worker.ts", import.meta.url), {
        type: "module",
        name: "heic-transcoder",
      });
    }
    return this.worker;
  }

  private resetWorker(worker: Worker): void {
    if (this.worker !== worker) return;
    worker.terminate();
    this.worker = null;
  }
}
