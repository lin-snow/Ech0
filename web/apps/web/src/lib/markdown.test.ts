import { describe, expect, it } from "vite-plus/test";
import { insertImages } from "@/lib/markdown";

describe("insertImages", () => {
  it("inserts a single image as a standalone paragraph at a cursor", () => {
    const body = "![photo](ech0://file/f1)";
    const snippet = `\n\n${body}\n\n`;
    const edit = insertImages("Hello world", { start: 5, end: 5 }, [
      { fileId: "f1", alt: "photo" },
    ]);

    expect(edit).toEqual({
      content: `Hello${snippet} world`,
      selection: { start: 5 + snippet.length, end: 5 + snippet.length },
    });
  });

  it("reuses existing blank lines at a paragraph boundary", () => {
    const edit = insertImages("Before\n\nAfter", { start: 8, end: 8 }, [
      { fileId: "f1", alt: "photo" },
    ]);

    const inserted = "![photo](ech0://file/f1)\n\n";
    expect(edit.content).toBe(`Before\n\n${inserted}After`);
    expect(edit.selection).toEqual({
      start: 8 + inserted.length,
      end: 8 + inserted.length,
    });
  });

  it("replaces selected text and escapes its alt text", () => {
    const edit = insertImages("Hello **old** world", { start: 8, end: 11 }, [
      { fileId: "f1", alt: "  a [b]\\c\n d  " },
    ]);

    expect(edit.content).toBe(
      "Hello **\n\n![a \\[b\\]\\\\c d](ech0://file/f1)\n\n** world",
    );
  });

  it("inserts multiple images as separate paragraphs with the cursor after the last", () => {
    const edit = insertImages("", { start: 0, end: 0 }, [
      { fileId: "f1", alt: "first" },
      { fileId: "f2", alt: "second" },
    ]);

    expect(edit.content).toBe(
      "![first](ech0://file/f1)\n\n![second](ech0://file/f2)",
    );
    expect(edit.selection).toEqual({
      start: edit.content.length,
      end: edit.content.length,
    });
  });

  it("leaves the content untouched when there is nothing to insert", () => {
    const selection = { start: 2, end: 2 };
    const edit = insertImages("abc", selection, []);

    expect(edit.content).toBe("abc");
    expect(edit.selection).toEqual(selection);
  });
});
