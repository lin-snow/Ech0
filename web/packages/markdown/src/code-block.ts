import { escapeHtml } from "./html";
import type { MarkdownLabels } from "./types";

/** A fenced block at or above this line count starts collapsed. */
export const CODE_BLOCK_COLLAPSE_THRESHOLD = 18;

/** Lines visible while a collapsible block is collapsed. */
export const CODE_BLOCK_COLLAPSED_LINES = 10;

type CodeBlockInput = {
  /** Highlighted or escaped code; already safe to embed. */
  bodyHtml: string;
  /** Validated fence language token, or an empty string. */
  language: string;
  /** Raw fence content, used only for the line count. */
  rawCode: string;
  labels: MarkdownLabels;
};

function lineCount(code: string): number {
  if (!code) return 0;
  // A fence's content always ends in a newline; do not count that empty tail
  // as a line, or every block would cross the threshold one line early.
  const body = code.endsWith("\n") ? code.slice(0, -1) : code;
  return body ? body.split(/\r?\n/).length : 0;
}

/**
 * Render the wrapper that carries the language label, copy button, and the
 * optional collapse control. Behaviour lives in the host; this module only
 * emits the markup contract.
 */
export function renderCodeBlock({ bodyHtml, language, rawCode, labels }: CodeBlockInput): string {
  const collapsible = lineCount(rawCode) >= CODE_BLOCK_COLLAPSE_THRESHOLD;
  const languageClass = language ? ` language-${language}` : "";
  const languageLabel = escapeHtml(language || "text");
  const expand = escapeHtml(labels.expand);
  const collapse = escapeHtml(labels.collapse);
  const copy = escapeHtml(labels.copy);
  const copied = escapeHtml(labels.copied);

  const toggle = collapsible
    ? `<button type="button" class="prose-code__toggle" data-prose-action="toggle" data-expand-label="${expand}" data-collapse-label="${collapse}" aria-expanded="false">${expand}</button>`
    : "";
  const copyButton = `<button type="button" class="prose-code__copy" data-prose-action="copy" data-copy-label="${copy}" data-copied-label="${copied}">${copy}</button>`;
  const attributes = collapsible
    ? ` data-collapsible="true" data-collapsed="true" style="--prose-code-collapsed-lines:${CODE_BLOCK_COLLAPSED_LINES}"`
    : "";

  return (
    `<div class="prose-code"${attributes}>` +
    `<div class="prose-code__header">` +
    `<span class="prose-code__lang">${languageLabel}</span>` +
    `<div class="prose-code__actions">${toggle}${copyButton}</div>` +
    `</div>` +
    `<div class="prose-code__body"><pre tabindex="0"><code class="hljs${languageClass}">${bodyHtml}</code></pre></div>` +
    `</div>`
  );
}
