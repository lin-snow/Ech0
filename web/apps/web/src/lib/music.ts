export type MusicProvider = "apple";

export interface ParsedMusicUrl {
  server: MusicProvider;
  type: "song" | "album";
  id: string;
}

/** Recognizes Apple Music page links. */
export function parseMusicUrl(value: string): ParsedMusicUrl | null {
  const url = value.trim();
  if (!/^https:\/\/music\.apple\.com(?=$|[/:?#])/i.test(url)) return null;

  const match = url.match(/\/(song|album)\/[^/]+\/(\d+)/);
  const id = match?.[2];
  if (!match?.[1] || !id) return null;
  return { server: "apple", type: match[1] === "album" ? "album" : "song", id };
}

/**
 * Extracts the first http(s) link (share text included) and reduces it to the
 * canonical provider URL.
 */
export function extractAndCleanMusicUrl(input: string): string | null {
  const text = input.trim();
  const rawUrl = text.match(/https?:\/\/[^\s]+/i)?.[0];
  if (!rawUrl) return null;

  const parsed = parseMusicUrl(rawUrl);
  if (!parsed) return null;
  return rawUrl.split("?")[0] ?? rawUrl;
}
