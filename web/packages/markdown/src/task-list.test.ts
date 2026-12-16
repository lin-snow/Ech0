import { describe, expect, it } from "vite-plus/test";

import { renderMarkdown } from "./index";
import type { MarkdownLabels } from "./index";

const labels: MarkdownLabels = {
  expand: "Expand",
  collapse: "Collapse",
  copy: "Copy",
  copied: "Copied",
  taskItem: "Task item",
};

describe("task lists", () => {
  it("renders checked and unchecked items", () => {
    const { html } = renderMarkdown("- [ ] pending item\n- [x] completed item", labels);

    expect(html).toContain('type="checkbox"');
    expect(html).toContain('aria-label="Task item"');
    expect(html).toContain("prose-task");
    expect(html).toContain("checked");
    expect(html).toContain("pending item");
  });

  it("renders task items in a loose list", () => {
    const { html } = renderMarkdown("- [ ] pending item\n\n- [X] completed item", labels);

    expect(html.match(/prose-task__checkbox/g)?.length).toBe(2);
    expect(html).toContain("checked");
  });

  it("leaves ordinary list items alone", () => {
    const { html } = renderMarkdown("- plain item", labels);

    expect(html).not.toContain("prose-task");
    expect(html).not.toContain("checkbox");
  });

  it("escapes the task label", () => {
    const { html } = renderMarkdown("- [ ] pending", { ...labels, taskItem: '"<&>"' });

    expect(html).toContain('aria-label="&quot;&lt;&amp;&gt;&quot;"');
  });
});
