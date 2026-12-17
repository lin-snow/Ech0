import { describe, expect, it } from "vite-plus/test";
import { safeRedirect } from "./url";

describe("safeRedirect", () => {
  it("keeps a same-origin path with search and hash", () => {
    expect(safeRedirect("/settings?tab=profile#top")).toBe("/settings?tab=profile#top");
  });

  it("falls back when the target is missing", () => {
    expect(safeRedirect(undefined)).toBe("/");
    expect(safeRedirect("", "/home")).toBe("/home");
  });

  it("rejects absolute URLs and protocol-relative paths", () => {
    expect(safeRedirect("https://evil.example/")).toBe("/");
    expect(safeRedirect("//evil.example/")).toBe("/");
  });

  it("rejects backslash tricks and non-path values", () => {
    expect(safeRedirect("/\\evil.example")).toBe("/");
    expect(safeRedirect("javascript:alert(1)")).toBe("/");
    expect(safeRedirect("settings")).toBe("/");
  });
});
