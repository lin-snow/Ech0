/** Where an input file was passed through instead of decoded to JPEG. */
export type HeicPassThroughReason = "not-heic" | "motion";

export interface HeicTranscodeOptions {
  signal?: AbortSignal;
}

export interface HeicTranscodeResult {
  /** The file to upload: the converted JPEG, or the original input. */
  file: File;
  /** True only when the pixels were decoded and re-encoded as JPEG. */
  converted: boolean;
  /** Set when the input is passed through untouched. */
  reason?: HeicPassThroughReason;
  width?: number;
  height?: number;
}

/**
 * An upload-time still normalizer. The composer depends on this contract, not
 * on libheif or a particular decoder, so the implementation can be replaced
 * without touching the attachment pipeline.
 */
export interface HeicTranscoder {
  transcode(file: File, options?: HeicTranscodeOptions): Promise<HeicTranscodeResult>;
}

export function abortError(): DOMException {
  return new DOMException("The operation was aborted.", "AbortError");
}

export function isAbortError(error: unknown): boolean {
  return (
    error instanceof DOMException && error.name === "AbortError"
  ) || (error instanceof Error && error.name === "AbortError");
}
