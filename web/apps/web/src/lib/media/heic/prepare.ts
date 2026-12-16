import { isHeicFile } from "./detect";
import { abortError, isAbortError, type HeicTranscoder } from "./types";

export interface PrepareImageOptions {
  transcoder: HeicTranscoder;
  signal?: AbortSignal;
}

/** True when at least one source needs the HEIC preparation phase. */
export function needsHeicPreparation(sources: readonly File[]): boolean {
  return sources.some((source) => isHeicFile(source));
}

/**
 * Upload-boundary normalization: every HEIC still becomes a JPEG in the same
 * slot, and any non-abort error keeps the original file so one bad image never
 * blocks the rest of the attachments. Files are prepared in order; the worker
 * behind the transcoder serializes decoding as well.
 */
export async function prepareImageSources(
  sources: readonly File[],
  options: PrepareImageOptions,
): Promise<File[]> {
  const prepared: File[] = [];
  for (const source of sources) {
    if (options.signal?.aborted) throw abortError();
    if (!isHeicFile(source)) {
      prepared.push(source);
      continue;
    }
    try {
      const result = await options.transcoder.transcode(source, { signal: options.signal });
      prepared.push(result.file);
    } catch (error) {
      if (options.signal?.aborted || isAbortError(error)) throw error;
      prepared.push(source);
    }
  }
  return prepared;
}
