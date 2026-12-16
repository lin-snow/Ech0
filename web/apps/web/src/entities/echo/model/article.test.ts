import { describe, expect, it } from "vite-plus/test";
import { articleExcerpt, readingMinutes } from "./article";

describe("articleExcerpt", () => {
  it("returns short text unchanged", () => {
    expect(articleExcerpt("A short **note**.", 40)).toBe("A short note.");
  });

  it("prefers a sentence boundary near the limit", () => {
    const source =
      "First sentence is here. Second sentence is much longer than the first one and keeps going.";

    expect(articleExcerpt(source, 40)).toBe("First sentence is here.");
  });

  it("backs off to a word boundary and marks the clip with an ellipsis", () => {
    expect(articleExcerpt("word ".repeat(10), 20)).toBe("word word word word…");
  });

  it("hard-clips long unbroken text without splitting a code point", () => {
    expect(articleExcerpt("😀".repeat(10), 5)).toBe("😀😀😀😀😀…");
  });

  it("does not count images or code blocks toward the excerpt", () => {
    const source = "![cover](a.png)\n\n```ts\nconst hidden = 1;\n```\n\nVisible text.";

    expect(articleExcerpt(source, 40)).toBe("Visible text.");
  });
});

describe("readingMinutes", () => {
  it("is at least one minute", () => {
    expect(readingMinutes("")).toBe(1);
    expect(readingMinutes("hello")).toBe(1);
  });

  it("counts CJK characters at 300 per minute", () => {
    expect(readingMinutes("字".repeat(300))).toBe(1);
    expect(readingMinutes("字".repeat(301))).toBe(2);
    expect(readingMinutes("字".repeat(900))).toBe(3);
  });

  it("counts Latin words at 200 per minute", () => {
    expect(readingMinutes("word ".repeat(200))).toBe(1);
    expect(readingMinutes("word ".repeat(201))).toBe(2);
  });

  it("ignores fenced code, images, and HTML tags", () => {
    const source = [
      "```ts",
      "word ".repeat(400),
      "```",
      "",
      "![cover](a.png)",
      "",
      "<div>tag</div>",
    ].join("\n");

    expect(readingMinutes(source)).toBe(1);
  });
});
