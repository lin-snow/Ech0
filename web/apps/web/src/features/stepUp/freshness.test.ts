import type { Session } from "@ech0/api-client";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import { FRESH_MARGIN_MS, isSessionFresh } from "./freshness";

const now = new Date("2026-01-01T00:00:00Z");

function session(freshUntil: string): Session {
  return { freshUntil } as Session;
}

describe("isSessionFresh", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("treats an absent session as stale", () => {
    expect(isSessionFresh(null)).toBe(false);
    expect(isSessionFresh(undefined)).toBe(false);
  });

  it("treats an unparseable window as stale", () => {
    expect(isSessionFresh(session("not-a-date"))).toBe(false);
  });

  it("accepts a window beyond the margin", () => {
    vi.useFakeTimers();
    vi.setSystemTime(now);
    expect(isSessionFresh(session("2026-01-01T00:00:31Z"))).toBe(true);
  });

  it("refreshes at the margin boundary", () => {
    vi.useFakeTimers();
    vi.setSystemTime(now);
    expect(isSessionFresh(session(new Date(now.getTime() + FRESH_MARGIN_MS).toISOString()))).toBe(
      false,
    );
    expect(
      isSessionFresh(session(new Date(now.getTime() + FRESH_MARGIN_MS - 1).toISOString())),
    ).toBe(false);
  });
});
