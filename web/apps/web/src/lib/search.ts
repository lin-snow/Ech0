/** The Echo list API rejects a search longer than this many UTF-8 bytes. */
export const SEARCH_MAX_BYTES = 128;

const encoder = new TextEncoder();

/**
 * Trim and cut a query to the API's byte limit without splitting a code point.
 * The limit counts bytes, so 100 Chinese characters (300 bytes) would be
 * rejected even though they fit a character-based cap.
 */
export function clampSearchQuery(value: string): string {
  const trimmed = value.trim();
  if (encoder.encode(trimmed).length <= SEARCH_MAX_BYTES) return trimmed;

  let end = 0;
  let bytes = 0;
  for (const char of trimmed) {
    bytes += encoder.encode(char).length;
    if (bytes > SEARCH_MAX_BYTES) break;
    end += char.length;
  }
  return trimmed.slice(0, end);
}
