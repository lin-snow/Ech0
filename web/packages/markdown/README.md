# @ech0/markdown

Framework-free Markdown rendering for Ech0. markdown-it turns untrusted source
into safe HTML; highlight.js lives in a lazy chunk. The package never touches
React, the DOM, the router, or an i18n runtime.

## Usage

```ts
import { loadHighlighter, renderMarkdown } from "@ech0/markdown";

const labels = {
  expand: "Expand",
  collapse: "Collapse",
  copy: "Copy",
  copied: "Copied",
  taskItem: "Task item",
};

const { html, highlightPending } = renderMarkdown(source, labels);

if (highlightPending) {
  await loadHighlighter();
  const coloured = renderMarkdown(source, labels).html;
}
```

`renderMarkdown` is synchronous. Paint `html` immediately; when
`highlightPending` is true, load the chunk and render the same source again.
Only token spans change, so the line boxes do not move.

`loadHighlighter()` resolves once the chunk has registered its languages. A
failed load rejects and clears its memo, so a later call can retry. Keep the
unhighlighted HTML on failure.

## Markup contract

```html
<div
  class="prose-code"
  data-collapsible="true"
  data-collapsed="true"
  style="--prose-code-collapsed-lines:10"
>
  <div class="prose-code__header">
    <span class="prose-code__lang">ts</span>
    <div class="prose-code__actions">
      <button
        type="button"
        class="prose-code__toggle"
        data-prose-action="toggle"
        data-expand-label="Expand"
        data-collapse-label="Collapse"
        aria-expanded="false"
      >
        Expand
      </button>
      <button
        type="button"
        class="prose-code__copy"
        data-prose-action="copy"
        data-copy-label="Copy"
        data-copied-label="Copied"
      >
        Copy
      </button>
    </div>
  </div>
  <div class="prose-code__body">
    <pre tabindex="0"><code class="hljs language-ts">…</code></pre>
  </div>
</div>
```

The package ships no CSS. The host styles `.prose` and the generated classes,
and owns the `--md-*` and `--md-syntax-*` variables. Behaviour selectors use the
`data-prose-action` attribute, so styling class names never drive interaction.
The host toggles `data-collapsed`, `aria-expanded`, and the button text.

Task items render as read-only checkboxes:

```html
<li class="prose-task">
  <input class="prose-task__checkbox" type="checkbox" aria-label="Task item" disabled checked />
  text
</li>
```

Only fenced code gets the header, copy control, and collapse. Indented code
blocks use markdown-it's default rendering.

## Security

- `html: false`; raw HTML is escaped, never rendered.
- A fence info string contributes a class only when it matches
  `^[A-Za-z0-9_+#.-]+$`. Everything else drops the language.
- Labels are HTML-escaped before they enter text or attributes.
- External links receive `target="_blank" rel="noopener noreferrer"`.

## API

```ts
type MarkdownLabels = {
  expand: string;
  collapse: string;
  copy: string;
  copied: string;
  taskItem: string;
};

type MarkdownRender = {
  html: string;
  highlightPending: boolean;
};

function renderMarkdown(source: string, labels: MarkdownLabels): MarkdownRender;
function isHighlighterReady(): boolean;
function loadHighlighter(): Promise<void>;
```

`CODE_BLOCK_COLLAPSE_THRESHOLD` (18 lines) and `CODE_BLOCK_COLLAPSED_LINES`
(10) are exported so tests and the host stylesheet stay aligned.

## Development

```sh
pnpm --filter @ech0/markdown build
pnpm --filter @ech0/markdown test
pnpm --filter @ech0/markdown type-check
```
