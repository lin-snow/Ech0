import { describe, expect, it } from "vite-plus/test";
import { SEARCH_MAX_BYTES, clampSearchQuery } from "./search";

describe("clampSearchQuery", () => {
  it("trims surrounding whitespace", () => {
    expect(clampSearchQuery("  hello  ")).toBe("hello");
  });

  it("keeps a query within the byte limit", () => {
    expect(clampSearchQuery("hello")).toBe("hello");
  });

  it("counts bytes rather than characters", () => {
    expect(clampSearchQuery("a".repeat(200))).toBe("a".repeat(SEARCH_MAX_BYTES));
  });

  it("cuts Chinese text at a character boundary", () => {
    const clipped = clampSearchQuery("回".repeat(100));

    expect(new TextEncoder().encode(clipped).length).toBeLessThanOrEqual(SEARCH_MAX_BYTES);
    expect(clipped).toBe("回".repeat(42));
  });
});
