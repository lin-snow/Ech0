import type { EchoExtensionDraft } from "@ech0/api-client";

import {
  extractAndCleanMusicUrl,
  parseMusicUrl,
  type MusicProvider,
  type ParsedMusicUrl,
} from "@/lib/music";

export { extractAndCleanMusicUrl, parseMusicUrl };
export type { MusicProvider, ParsedMusicUrl };

export type ExtensionKind = EchoExtensionDraft["type"];

/** The editable text form of an extension; `buildExtension` turns it into a payload. */
export interface ExtensionDraft {
  kind: ExtensionKind;
  url: string;
  site: string;
  title: string;
  label: string;
  latitude: string;
  longitude: string;
}

export type ExtensionError =
  | "music.url"
  | "video.url"
  | "github.url"
  | "website.site"
  | "location.label"
  | "location.coordinates"
  | "tweet.url";

export const EXTENSION_KINDS = [
  "website",
  "music",
  "video",
  "github_project",
  "tweet",
  "location",
] as const satisfies readonly ExtensionKind[];

export function emptyExtension(kind: ExtensionKind): ExtensionDraft {
  return { kind, url: "", site: "", title: "", label: "", latitude: "", longitude: "" };
}

const BILIBILI_ID = /(BV[0-9A-Za-z]{10})/;
const YOUTUBE_ID =
  /(?:https?:\/\/(?:www\.)?)?(?:youtu\.be\/|youtube\.com\/(?:(?:watch)?\?(?:.*&)?v(?:i)?=|(?:embed|shorts|live)\/))([\w-]+)/;
const TWEET_HOST_PATTERN = /^(?:www\.)?(?:x|twitter)\.com$/i;
const TWEET_PATH_PATTERN = /^\/([A-Za-z0-9_]{1,15})\/status(?:es)?\/(\d{1,32})\b/;
const GITHUB_NAME = /^[A-Za-z0-9_.-]+$/;

export function buildExtension(draft: ExtensionDraft): {
  extension: EchoExtensionDraft | null;
  error: ExtensionError | null;
} {
  switch (draft.kind) {
    case "music": {
      const url = extractAndCleanMusicUrl(draft.url);
      if (!url) return fail("music.url");
      return ok({ type: "music", payload: { url } });
    }

    case "video": {
      const source = draft.url.trim();
      const bilibili = source.match(BILIBILI_ID)?.[1];
      if (bilibili) return ok({ type: "video", payload: { videoId: bilibili } });
      const youtube = source.match(YOUTUBE_ID)?.[1];
      if (youtube) return ok({ type: "video", payload: { videoId: youtube } });
      return fail("video.url");
    }

    case "github_project": {
      const repoUrl = parseGitHubRepo(draft.url);
      if (!repoUrl) return fail("github.url");
      return ok({ type: "github_project", payload: { repoUrl } });
    }

    case "website": {
      const site = parseHttpUrl(draft.site);
      if (!site) return fail("website.site");
      const host = site.hostname.replace(/^www\./i, "");
      return ok({
        type: "website",
        payload: { site: site.toString(), title: draft.title.trim() || host },
      });
    }

    case "tweet": {
      const tweet = parseTweetUrl(draft.url);
      if (!tweet) return fail("tweet.url");
      return ok({ type: "tweet", payload: tweet });
    }

    case "location": {
      const placeholder = draft.label.trim();
      if (!placeholder) return fail("location.label");
      const latitude = coordinate(draft.latitude, 90);
      const longitude = coordinate(draft.longitude, 180);
      if (latitude === null || longitude === null) return fail("location.coordinates");
      return ok({ type: "location", payload: { placeholder, latitude, longitude } });
    }
  }
}

/** The editable form of an already applied extension, for the editor. */
export function draftOf(extension: EchoExtensionDraft | null): ExtensionDraft {
  if (!extension) return emptyExtension("website");
  const base = emptyExtension(extension.type);

  switch (extension.type) {
    case "music":
      return { ...base, url: extension.payload.url };
    case "video":
      return { ...base, url: extension.payload.videoId };
    case "github_project":
      return { ...base, url: extension.payload.repoUrl };
    case "website":
      return { ...base, site: extension.payload.site, title: extension.payload.title };
    case "tweet":
      return { ...base, url: extension.payload.url };
    case "location":
      return {
        ...base,
        label: extension.payload.placeholder,
        latitude: String(extension.payload.latitude),
        longitude: String(extension.payload.longitude),
      };
  }
}

function ok(extension: EchoExtensionDraft) {
  return { extension, error: null as ExtensionError | null };
}

function fail(error: ExtensionError) {
  return { extension: null as EchoExtensionDraft | null, error };
}

export interface ParsedTweet {
  url: string;
  username: string;
  statusId: string;
}

/** Recognizes x.com / twitter.com post links and canonicalizes them on x.com. */
export function parseTweetUrl(input: string): ParsedTweet | null {
  const raw = input.trim();
  if (!raw) return null;

  let parsed: URL;
  try {
    parsed = new URL(raw);
  } catch {
    return null;
  }

  if (!TWEET_HOST_PATTERN.test(parsed.hostname)) return null;

  const match = parsed.pathname.match(TWEET_PATH_PATTERN);
  const username = match?.[1];
  const statusId = match?.[2];
  if (!username || !statusId) return null;

  return {
    url: `https://x.com/${username}/status/${statusId}`,
    username,
    statusId,
  };
}

function parseHttpUrl(value: string): URL | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  try {
    const url = new URL(/^[a-z][a-z\d+.-]*:\/\//i.test(trimmed) ? trimmed : `https://${trimmed}`);
    return url.protocol === "http:" || url.protocol === "https:" ? url : null;
  } catch {
    return null;
  }
}

function parseGitHubRepo(value: string): string | null {
  const trimmed = value.trim().replace(/\.git$/i, "");
  if (!trimmed) return null;

  const parts = trimmed.split("/");
  if (parts.length === 2) {
    const [owner, repo] = parts;
    if (owner && repo && GITHUB_NAME.test(owner) && GITHUB_NAME.test(repo)) {
      return `https://github.com/${owner}/${repo}`;
    }
  }

  const url = parseHttpUrl(trimmed);
  if (!url) return null;
  if (url.hostname.replace(/^www\./i, "").toLowerCase() !== "github.com") return null;

  const [owner, repo] = url.pathname.split("/").filter(Boolean);
  if (!owner || !repo || !GITHUB_NAME.test(owner) || !GITHUB_NAME.test(repo)) return null;
  return `https://github.com/${owner}/${repo}`;
}

function coordinate(value: string, limit: number): number | null {
  if (!value.trim()) return null;
  const parsed = Number(value);
  return Number.isFinite(parsed) && Math.abs(parsed) <= limit ? parsed : null;
}
