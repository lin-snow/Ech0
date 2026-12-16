import type { MarkdownIt } from "markdown-it";

import { escapeHtml } from "./html";
import type { RenderEnv } from "./types";

const TASK_MARKER = /^\[( |x|X)\]\s+/;

/**
 * Turn list items that start with `[ ]` or `[x]` into read-only checkboxes.
 * The accessible label arrives through the render env so the package owns no
 * i18n runtime.
 */
export function taskListPlugin(md: MarkdownIt): void {
  md.core.ruler.after("inline", "ech0_task_list", (state) => {
    const env = state.env as RenderEnv;
    const taskLabel = escapeHtml(env.labels.taskItem);
    const { tokens } = state;

    for (let i = 0; i < tokens.length; i += 1) {
      const item = tokens[i];
      if (item?.type !== "list_item_open") continue;

      let inlineIndex = -1;
      for (let j = i + 1; j < tokens.length; j += 1) {
        const token = tokens[j];
        if (!token || token.type === "list_item_close") break;
        if (token.type === "inline") {
          inlineIndex = j;
          break;
        }
      }
      if (inlineIndex < 0) continue;

      const inline = tokens[inlineIndex];
      const first = inline?.children?.[0];
      if (!first || first.type !== "text") continue;

      const match = first.content.match(TASK_MARKER);
      if (!match) continue;

      const checked = match[1]?.toLowerCase() === "x";
      first.content = first.content.slice(match[0].length);
      if (inline) inline.content = inline.content.replace(TASK_MARKER, "");

      item.attrJoin("class", "prose-task");

      const checkbox = new state.Token("html_inline", "", 0);
      checkbox.content = `<input class="prose-task__checkbox" type="checkbox" aria-label="${taskLabel}" disabled${checked ? " checked" : ""}> `;
      inline?.children?.unshift(checkbox);
    }
  });
}
