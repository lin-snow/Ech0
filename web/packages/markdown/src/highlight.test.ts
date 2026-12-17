import { describe, expect, it } from "vite-plus/test";

import { isHighlighterReady, loadHighlighter, renderMarkdown } from "./index";
import type { MarkdownLabels } from "./index";

const labels: MarkdownLabels = {
  expand: "Expand",
  collapse: "Collapse",
  copy: "Copy",
  copied: "Copied",
  taskItem: "Task item",
};

describe("highlighter", () => {
  it("loads the chunk once and highlights registered languages", async () => {
    expect(isHighlighterReady()).toBe(false);

    const source = "```ts\nconst answer = 42\n```";
    const before = renderMarkdown(source, labels);
    expect(before.highlightPending).toBe(true);
    expect(before.html).not.toContain("hljs-keyword");

    await loadHighlighter();
    expect(isHighlighterReady()).toBe(true);

    const after = renderMarkdown(source, labels);
    expect(after.highlightPending).toBe(false);
    expect(after.html).toContain("hljs-keyword");
  });

  it("highlights aliases through the canonical language", async () => {
    await loadHighlighter();

    const { html, highlightPending } = renderMarkdown("```ts\nconst x = 1\n```", labels);

    expect(highlightPending).toBe(false);
    expect(html).toContain("hljs-keyword");
  });

  it("falls back to escaped text for unsupported languages", async () => {
    await loadHighlighter();

    const { html, highlightPending } = renderMarkdown("```brainfuck\n+[->+<]\n```", labels);

    expect(highlightPending).toBe(false);
    expect(html).toContain("+[-&gt;+&lt;]");
    expect(html).not.toContain("hljs-string");
  });
});
