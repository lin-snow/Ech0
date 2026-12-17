import { describe, expect, it } from "vite-plus/test";

import { CODE_BLOCK_COLLAPSE_THRESHOLD, CODE_BLOCK_COLLAPSED_LINES, renderMarkdown } from "./index";
import type { MarkdownLabels } from "./index";

const labels: MarkdownLabels = {
  expand: "Expand",
  collapse: "Collapse",
  copy: "Copy",
  copied: "Copied",
  taskItem: "Task item",
};

function fenced(lineTotal: number, language = "ts"): string {
  return [
    "```" + language,
    ...Array.from({ length: lineTotal }, (_, index) => `line_${index + 1}`),
    "```",
  ].join("\n");
}

describe("code blocks", () => {
  it("does not collapse short blocks", () => {
    const { html } = renderMarkdown(fenced(CODE_BLOCK_COLLAPSE_THRESHOLD - 1), labels);

    expect(html).not.toContain("data-collapsible");
    expect(html).not.toContain("prose-code__toggle");
  });

  it("collapses blocks at the threshold", () => {
    const { html } = renderMarkdown(fenced(CODE_BLOCK_COLLAPSE_THRESHOLD), labels);

    expect(html).toContain('data-collapsible="true"');
    expect(html).toContain('data-collapsed="true"');
    expect(html).toContain(`--prose-code-collapsed-lines:${CODE_BLOCK_COLLAPSED_LINES}`);
    expect(html).toContain('aria-expanded="false"');
    expect(html).toContain(">Expand</button>");
  });

  it("always emits the copy control", () => {
    const { html } = renderMarkdown(fenced(3), labels);

    expect(html).toContain('data-prose-action="copy"');
    expect(html).toContain('data-copy-label="Copy"');
    expect(html).toContain('data-copied-label="Copied"');
  });

  it("escapes labels that enter attributes and text", () => {
    const escaped: MarkdownLabels = {
      ...labels,
      expand: '<b>&"',
      copy: "'quoted'",
    };

    const { html } = renderMarkdown(fenced(CODE_BLOCK_COLLAPSE_THRESHOLD), escaped);

    expect(html).toContain("&lt;b&gt;&amp;&quot;");
    expect(html).not.toContain("<b>");
    expect(html).toContain("&#39;quoted&#39;");
  });

  it("keeps the code text intact and escaped", () => {
    const { html } = renderMarkdown(fenced(2), labels);

    expect(html).toContain("line_1");
    expect(html).toContain("line_2");
    expect(html).not.toContain("```");
  });
});
