import { describe, expect, it } from "vite-plus/test";

import { markdownToPlainText, renderMarkdown } from "./index";
import type { MarkdownLabels } from "./index";

const labels: MarkdownLabels = {
  expand: "Expand",
  collapse: "Collapse",
  copy: "Copy",
  copied: "Copied",
  taskItem: "Task item",
};

describe("renderMarkdown", () => {
  it("opens external links in a new tab", () => {
    const { html } = renderMarkdown("[echo](https://example.com)", labels);

    expect(html).toContain('target="_blank"');
    expect(html).toContain('rel="noopener noreferrer"');
  });

  it("escapes raw HTML instead of rendering it", () => {
    const { html } = renderMarkdown('<script>alert("xss")</script>', labels);

    expect(html).toContain("&lt;script&gt;");
    expect(html).not.toContain("<script>");
  });

  it("never lets an unsafe fence token reach an attribute", () => {
    const { html } = renderMarkdown('```x"onmouseover="alert(1)\nhello\n```', labels);

    expect(html).not.toContain("onmouseover");
    expect(html).toContain('class="hljs"');
  });

  it("keeps a valid language token in the class", () => {
    const { html } = renderMarkdown("```c++\nint main() {}\n```", labels);

    expect(html).toContain('class="hljs language-c++"');
    expect(html).toContain('<span class="prose-code__lang">c++</span>');
  });

  it("autolinks only addresses with a protocol", () => {
    const { html } = renderMarkdown("看 https://ech0.cc 和 ech0.cc", labels);

    expect(html).toContain('<a href="https://ech0.cc"');
    expect(html).toContain("和 ech0.cc");
  });

  it("reports pending highlighting until the chunk is loaded", () => {
    const fenced = renderMarkdown("```ts\nconst answer = 42\n```", labels);
    expect(fenced.highlightPending).toBe(true);
    expect(fenced.html).toContain("const answer = 42");

    const plain = renderMarkdown("普通段落", labels);
    expect(plain.highlightPending).toBe(false);

    const unknown = renderMarkdown("```unknown\nhello\n```", labels);
    expect(unknown.highlightPending).toBe(false);
  });

  it("keys the cache by labels as well as source", () => {
    const source = "- [ ] pending";

    const first = renderMarkdown(source, { ...labels, taskItem: "任务A" });
    const second = renderMarkdown(source, { ...labels, taskItem: "任务B" });

    expect(first.html).toContain('aria-label="任务A"');
    expect(first.html).not.toContain("任务B");
    expect(second.html).toContain('aria-label="任务B"');
    expect(second.html).not.toContain("任务A");
  });

  it("renders an empty source to an empty document", () => {
    expect(renderMarkdown("", labels)).toEqual({ html: "", highlightPending: false });
  });
});

describe("echo profile", () => {
  it("demotes a heading to a bold paragraph", () => {
    const { html } = renderMarkdown("# Title", labels, { profile: "echo" });

    expect(html).toContain('<p class="prose-heading">Title</p>');
    expect(html).not.toContain("<h1");
  });

  it("turns an image into a link instead of an embed", () => {
    const { html } = renderMarkdown("![shot](https://example.com/a.png)", labels, {
      profile: "echo",
    });

    expect(html).toContain(
      '<a href="https://example.com/a.png" target="_blank" rel="noopener noreferrer">shot</a>',
    );
    expect(html).not.toContain("<img");
  });

  it("falls back to source text for a table", () => {
    const source = "| a | b |\n| - | - |\n| 1 | 2 |";

    expect(renderMarkdown(source, labels, { profile: "echo" }).html).not.toContain("<table");
    expect(renderMarkdown(source, labels).html).toContain("<table");
  });

  it("wraps a feed body in the collapsible shell", () => {
    const { html } = renderMarkdown("hello", labels, { profile: "echo" });

    expect(html).toContain('class="prose-collapse"');
    expect(html).toContain('data-prose-action="body"');
    expect(html).toContain('aria-expanded="false"');
  });

  it("leaves a detail body uncollapsed", () => {
    const { html } = renderMarkdown("hello", labels, { profile: "echo", collapse: false });

    expect(html).not.toContain("prose-collapse");
  });

  it("keys the cache by profile", () => {
    const source = "hello";

    expect(renderMarkdown(source, labels).html).not.toBe(
      renderMarkdown(source, labels, { profile: "echo" }).html,
    );
  });
});

describe("markdownToPlainText", () => {
  it("keeps readable text and drops Markdown, images, code, and HTML", () => {
    const source = [
      "# Heading",
      "",
      "Hello **world** with [a link](https://example.com) and ![shot](a.png).",
      "",
      "```ts",
      "const hidden = true;",
      "```",
      "",
      "<div>raw <span>html</span></div>",
      "",
      "| a | b |",
      "| - | - |",
      "| 1 | 2 |",
    ].join("\n");

    expect(markdownToPlainText(source)).toBe(
      "Heading Hello world with a link and . raw html a b 1 2",
    );
  });

  it("returns an empty string for an empty source", () => {
    expect(markdownToPlainText("")).toBe("");
  });
});
