/** Converts a measured millisecond duration to seconds, or 0 when unknown. */
export function durationSecondsFromMs(durationMs: number | undefined): number {
  return typeof durationMs === "number" && Number.isFinite(durationMs) && durationMs > 0
    ? durationMs / 1000
    : 0;
}

/** Reads a finite, positive duration from a media element, falling back to metadata. */
export function mediaDurationSeconds(
  media: Pick<HTMLMediaElement, "duration">,
  fallbackMs?: number,
): number {
  return Number.isFinite(media.duration) && media.duration > 0
    ? media.duration
    : durationSecondsFromMs(fallbackMs);
}

/** Formats seconds as `m:ss`, or `h:mm:ss` from one hour on. */
export function formatMediaTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return "0:00";
  const total = Math.floor(seconds);
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const secs = total % 60;
  if (hours > 0) {
    return `${hours}:${String(minutes).padStart(2, "0")}:${String(secs).padStart(2, "0")}`;
  }
  return `${minutes}:${String(secs).padStart(2, "0")}`;
}
