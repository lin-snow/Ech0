import { queryOptions, useQuery } from "@tanstack/react-query";

export type MusicProvider = "netease" | "tencent" | "apple";

export interface ParsedMusicUrl {
  server: MusicProvider;
  type: "song" | "playlist" | "album";
  id: string;
}

/** Recognizes NetEase, QQ Music, and Apple Music page links. */
export function parseMusicUrl(value: string): ParsedMusicUrl | null {
  const url = value.trim();

  if (/^https:\/\/([a-z0-9-]+\.)*music\.163\.com(?=$|[/:?#])/i.test(url)) {
    const id = url.match(/[?&]id=(\d+)/)?.[1];
    if (!id) return null;

    let type: "song" | "playlist" | undefined;
    if (/(\/|#\/|\/m\/)song/.test(url)) {
      type = "song";
    } else if (/(\/|#\/|\/m\/)playlist/.test(url)) {
      type = "playlist";
    }

    if (!type) return null;
    return { server: "netease", type, id };
  }

  if (/^https:\/\/([a-z0-9-]+\.)*qq\.com(?=$|[/:?#])/i.test(url)) {
    const newSongId = url.match(/songDetail\/([a-zA-Z0-9]+)/)?.[1];
    if (newSongId) return { server: "tencent", type: "song", id: newSongId };

    const oldSongId = url.match(/[?&]songid=(\d+)/)?.[1];
    if (oldSongId) return { server: "tencent", type: "song", id: oldSongId };

    const playlistId = url.match(/\/playlist\/(\d+)/i)?.[1];
    if (playlistId) return { server: "tencent", type: "playlist", id: playlistId };
    return null;
  }

  if (/^https:\/\/music\.apple\.com(?=$|[/:?#])/i.test(url)) {
    const match = url.match(/\/(song|album)\/[^/]+\/(\d+)/);
    const id = match?.[2];
    if (!match?.[1] || !id) return null;
    return { server: "apple", type: match[1] === "album" ? "album" : "song", id };
  }

  return null;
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

  switch (parsed.server) {
    case "netease":
      return `https://music.163.com/#/${parsed.type}?id=${parsed.id}`;
    case "tencent":
      if (parsed.type === "song") return `https://y.qq.com/n/ryqq_v2/songDetail/${parsed.id}`;
      if (parsed.type === "playlist") return `https://y.qq.com/n/ryqq_v2/playlist/${parsed.id}`;
      return null;
    case "apple":
      return rawUrl.split("?")[0] ?? rawUrl;
  }
}

export interface MusicTrack {
  name: string;
  artist: string;
  url: string;
  cover: string;
}

interface MetingTrack {
  url?: unknown;
  name?: unknown;
  title?: unknown;
  artist?: unknown;
  author?: unknown;
  cover?: unknown;
  pic?: unknown;
}

function text(value: unknown): string {
  return typeof value === "string" ? value.trim() : "";
}

/** Turns the first track of a Meting API answer into one playable row. */
export function normalizeMetingTrack(payload: unknown): MusicTrack | null {
  const first = Array.isArray(payload) ? payload[0] : payload;
  if (!first || typeof first !== "object") return null;

  const item = first as MetingTrack;
  const url = text(item.url);
  if (!url) return null;

  return {
    name: text(item.name) || text(item.title),
    artist: text(item.artist) || text(item.author),
    url,
    cover: text(item.cover) || text(item.pic),
  };
}

/**
 * Builds the Meting API URL for a recognized non-Apple provider page. A
 * template such as `https://api.example.com/:server/:type/:id` is filled in;
 * otherwise the parameters are appended to the configured endpoint.
 */
export function buildMetingUrl(api: string, info: ParsedMusicUrl): string | null {
  if (info.server === "apple") return null;
  const base = api.trim();
  if (!base) return null;

  const params: Record<string, string> = {
    server: info.server,
    type: info.type,
    id: info.id,
    auth: "",
    r: String(Math.random()),
  };
  if (/:(server|type|id|auth|r)\b/.test(base)) {
    return Object.entries(params).reduce(
      (url, [key, value]) => url.replaceAll(`:${key}`, encodeURIComponent(value)),
      base,
    );
  }

  const separator = base.includes("?") ? "&" : "?";
  return `${base}${separator}${new URLSearchParams(params).toString()}`;
}

/** Track metadata for one music card. Disabled when no Meting endpoint is set. */
export function musicTrackQuery(api: string, info: ParsedMusicUrl | null) {
  const endpoint = info ? buildMetingUrl(api, info) : null;
  return queryOptions({
    queryKey: ["music", "track", info?.server ?? "", info?.type ?? "", info?.id ?? "", api] as const,
    enabled: Boolean(endpoint),
    staleTime: 5 * 60_000,
    retry: false,
    queryFn: async ({ signal }): Promise<MusicTrack> => {
      if (!endpoint) throw new Error("music: meting endpoint is not configured");
      const response = await fetch(endpoint, { headers: { Accept: "application/json" }, signal });
      if (!response.ok) throw new Error(`music: ${response.status}`);
      const track = normalizeMetingTrack(await response.json());
      if (!track) throw new Error("music: no playable track");
      return track;
    },
  });
}

export function useMusicTrack(api: string, info: ParsedMusicUrl | null) {
  return useQuery(musicTrackQuery(api, info));
}
