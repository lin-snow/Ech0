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
  it("reduces NetEase, QQ, and Apple shares to canonical URLs", () => {
    expect(extractAndCleanMusicUrl("https://music.163.com/song?id=123456")).toBe(
      "https://music.163.com/#/song?id=123456",
    );
    expect(
      extractAndCleanMusicUrl("分享单曲 https://y.music.163.com/m/song?id=42&userid=1 来自网易云音乐"),
    ).toBe("https://music.163.com/#/song?id=42");
    expect(extractAndCleanMusicUrl("https://music.163.com/#/playlist?id=99")).toBe(
      "https://music.163.com/#/playlist?id=99",
    );
    expect(
      extractAndCleanMusicUrl("https://y.qq.com/n/ryqq/songDetail/0039MnYb0qxYhV"),
    ).toBe("https://y.qq.com/n/ryqq_v2/songDetail/0039MnYb0qxYhV");
    expect(extractAndCleanMusicUrl("https://i.y.qq.com/v8/playsong.html?songid=321")).toBe(
      "https://y.qq.com/n/ryqq_v2/songDetail/321",
    );
    expect(extractAndCleanMusicUrl("https://y.qq.com/n/ryqq/playlist/456")).toBe(
      "https://y.qq.com/n/ryqq_v2/playlist/456",
    );
    expect(
      extractAndCleanMusicUrl("https://music.apple.com/cn/song/hello/1440857781?i=1440857782"),
    ).toBe("https://music.apple.com/cn/song/hello/1440857781");
  });

  it("rejects unsupported or malformed music links", () => {
    expect(parseMusicUrl("https://music.163.com/song?id=123")).toMatchObject({
      server: "netease",
      type: "song",
      id: "123",
    });
    expect(parseMusicUrl("https://music.163.com/song?userid=1")).toBeNull();
    expect(parseMusicUrl("https://music.apple.com.evil.com/song/x/123")).toBeNull();
    expect(parseMusicUrl("https://qq.com.evil.com/songDetail/abc")).toBeNull();
    expect(parseMusicUrl("https://spotify.com/track/123")).toBeNull();
    expect(buildExtension(draft("music", "https://spotify.com/track/123"))).toEqual({
      extension: null,
      error: "music.url",
    });
    expect(buildExtension(draft("music", "https://music.163.com/song?id=123"))).toEqual({
      extension: { type: "music", payload: { url: "https://music.163.com/#/song?id=123" } },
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
