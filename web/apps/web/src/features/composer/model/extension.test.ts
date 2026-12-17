import { describe, expect, it } from "vite-plus/test";
import {
  buildExtension,
  emptyExtension,
  extractAndCleanMusicUrl,
  parseMusicUrl,
  parseTweetUrl,
} from "./extension";

function draft(kind: Parameters<typeof buildExtension>[0]["kind"], url: string) {
  return { ...emptyExtension(kind), url };
}

describe("composer extension parsing", () => {
  it("reduces Apple Music shares to canonical URLs", () => {
    expect(
      extractAndCleanMusicUrl("https://music.apple.com/cn/song/hello/1440857781?i=1440857782"),
    ).toBe("https://music.apple.com/cn/song/hello/1440857781");
    expect(
      extractAndCleanMusicUrl("https://music.apple.com/cn/album/hello/1440857780"),
    ).toBe("https://music.apple.com/cn/album/hello/1440857780");
  });

  it("rejects unsupported or malformed music links", () => {
    expect(parseMusicUrl("https://music.apple.com/cn/song/hello/1440857781")).toMatchObject({
      server: "apple",
      type: "song",
      id: "1440857781",
    });
    expect(parseMusicUrl("https://music.apple.com/cn/album/hello/1440857780")?.type).toBe("album");
    expect(parseMusicUrl("https://music.apple.com.evil.com/song/x/123")).toBeNull();
    expect(parseMusicUrl("https://music.163.com/song?id=123")).toBeNull();
    expect(parseMusicUrl("https://y.qq.com/n/ryqq/songDetail/abc")).toBeNull();
    expect(parseMusicUrl("https://spotify.com/track/123")).toBeNull();
    expect(buildExtension(draft("music", "https://spotify.com/track/123"))).toEqual({
      extension: null,
      error: "music.url",
    });
    expect(
      buildExtension(
        draft("music", "https://music.apple.com/cn/song/hello/1440857781?i=1440857782"),
      ),
    ).toEqual({
      extension: {
        type: "music",
        payload: { url: "https://music.apple.com/cn/song/hello/1440857781" },
      },
      error: null,
    });
  });

  it("extracts Bilibili BV ids and YouTube links with the legacy patterns", () => {
    expect(
      buildExtension(
        draft("video", "https://www.bilibili.com/video/BV1GJ411x7h7/?share_source=copy"),
      ).extension,
    ).toEqual({ type: "video", payload: { videoId: "BV1GJ411x7h7" } });
    expect(buildExtension(draft("video", "BV1GJ411x7h7")).extension).toEqual({
      type: "video",
      payload: { videoId: "BV1GJ411x7h7" },
    });
    expect(
      buildExtension(draft("video", "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=10"))
        .extension,
    ).toEqual({ type: "video", payload: { videoId: "dQw4w9WgXcQ" } });
    expect(buildExtension(draft("video", "https://youtu.be/dQw4w9WgXcQ")).extension).toEqual({
      type: "video",
      payload: { videoId: "dQw4w9WgXcQ" },
    });
    expect(
      buildExtension(draft("video", "https://www.youtube.com/shorts/dQw4w9WgXcQ")).extension,
    ).toEqual({ type: "video", payload: { videoId: "dQw4w9WgXcQ" } });
    expect(buildExtension(draft("video", "dQw4w9WgXcQ"))).toEqual({
      extension: null,
      error: "video.url",
    });
  });

  it("canonicalizes x.com and twitter.com post links on x.com", () => {
    expect(parseTweetUrl("https://twitter.com/user/status/1234567890123456789?s=20")).toEqual({
      url: "https://x.com/user/status/1234567890123456789",
      username: "user",
      statusId: "1234567890123456789",
    });
    expect(parseTweetUrl("https://www.x.com/user/statuses/42")).toEqual({
      url: "https://x.com/user/status/42",
      username: "user",
      statusId: "42",
    });
    expect(buildExtension(draft("tweet", "https://mobile.twitter.com/user/status/1"))).toEqual({
      extension: null,
      error: "tweet.url",
    });
    expect(
      buildExtension(draft("tweet", `https://x.com/user/status/${"1".repeat(33)}`)),
    ).toEqual({
      extension: null,
      error: "tweet.url",
    });
    expect(buildExtension(draft("tweet", "https://x.com/user"))).toEqual({
      extension: null,
      error: "tweet.url",
    });
  });
});
