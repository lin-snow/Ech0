import MarkdownIt from "markdown-it";
import type { MarkdownIt as MarkdownItInstance, Token as MarkdownToken } from "markdown-it";

import { renderCodeBlock } from "./code-block";
import { escapeHtml } from "./html";
import { highlightCode, isHighlighterReady } from "./highlighter";
import { parseLanguageToken, resolveLanguage } from "./languages";
import { taskListPlugin } from "./task-list";
import type {
  MarkdownLabels,
  MarkdownOptions,
  MarkdownProfile,
  MarkdownRender,
  RenderEnv,
} from "./types";

const RENDER_CACHE_LIMIT = 120;
const renderCache = new Map<string, string>();

/** The profile a caller gets when it does not name one. */
const DEFAULT_PROFILE: MarkdownProfile = "article";

/** Plain text extraction needs a well-formed env for the parse plugins. */
const PLAIN_TEXT_LABELS: MarkdownLabels = {
  expand: "",
  collapse: "",
  copy: "",
  copied: "",
  taskItem: "",
};

function installFenceRenderer(instance: MarkdownItInstance): void {
  instance.renderer.rules.fence = (tokens, idx, _options, env) => {
    const token = tokens[idx];
    if (!token) return "";

    const state = env as RenderEnv;
    const language = parseLanguageToken(token.info);
    const canonical = language ? resolveLanguage(language) : null;

    const highlighted = canonical ? highlightCode(token.content, canonical) : null;
    let bodyHtml: string;

    if (highlighted !== null) {
      bodyHtml = highlighted;
    } else {
      bodyHtml = escapeHtml(token.content);
      // Only a missing chunk keeps the render pending. A highlighting failure
      // after load must not make the host retry forever.
      if (canonical && !isHighlighterReady()) {
        state.highlightPending = true;
      }
    }

    return renderCodeBlock({
      bodyHtml,
      language,
      rawCode: token.content,
      labels: state.labels,
    });
  };
}

function installLinkRenderer(instance: MarkdownItInstance): void {
  const defaultLinkOpen = instance.renderer.rules.link_open;

  instance.renderer.rules.link_open = (tokens, idx, options, env, self) => {
    const token = tokens[idx];
    const href = String(token?.attrGet("href") ?? "");

    if (/^https?:\/\//i.test(href)) {
      token?.attrSet("target", "_blank");
      token?.attrSet("rel", "noopener noreferrer");
    }

    return defaultLinkOpen
      ? defaultLinkOpen(tokens, idx, options, env, self)
      : self.renderToken(tokens, idx, options);
  };
}

/**
 * The `echo` profile renders what a short post may contain: a heading becomes
 * a bold paragraph, an image becomes a link, and a table falls back to its
 * source text. A surface that shows a whole article stays on `article`.
 */
function installEchoRules(instance: MarkdownItInstance): void {
  instance.disable("table");

  instance.renderer.rules.heading_open = () => '<p class="prose-heading">';
  instance.renderer.rules.heading_close = () => "</p>\n";

  instance.renderer.rules.image = (tokens, idx) => {
    const token = tokens[idx];
    const src = String(token?.attrGet("src") ?? "");
    if (!src) return escapeHtml(token?.content ?? "");

    const label = token?.content || src;
    const href = escapeHtml(src);

    return (
      `<a href="${href}" target="_blank" rel="noopener noreferrer">` +
      `${escapeHtml(label)}</a>`
    );
  };
}

function createMarkdown(profile: MarkdownProfile): MarkdownItInstance {
  const instance = new MarkdownIt({
    html: false,
    linkify: true,
    typographer: false,
  });

  taskListPlugin(instance);
  installFenceRenderer(instance);
  installLinkRenderer(instance);
  if (profile === "echo") installEchoRules(instance);

  return instance;
}

const markdownByProfile: Record<MarkdownProfile, MarkdownItInstance> = {
  article: createMarkdown("article"),
  echo: createMarkdown("echo"),
};

function collectInlineText(tokens: readonly MarkdownToken[]): string {
  let text = "";
  for (const token of tokens) {
    if (token.type === "text" || token.type === "code_inline") {
      text += token.content;
    } else if (token.type === "softbreak" || token.type === "hardbreak") {
      text += " ";
    } else if (token.type === "image" || token.type === "html_inline") {
      continue;
    } else if (token.children) {
      text += collectInlineText(token.children);
    }
  }
  return text;
}

/**
 * Extract an Article's readable text for previews: Markdown syntax, images,
 * code blocks, and HTML are dropped, and whitespace is collapsed.
 */
export function markdownToPlainText(source: string): string {
  if (!source) return "";

  const env: RenderEnv = { labels: PLAIN_TEXT_LABELS, highlightPending: false };
  const tokens = markdownByProfile.article.parse(source, env);
  const parts: string[] = [];
  for (const token of tokens) {
    if (token.type === "inline") {
      parts.push(collectInlineText(token.children ?? []));
    } else if (
      token.type === "fence" ||
      token.type === "code_block" ||
      token.type === "html_block"
    ) {
      continue;
    }
  }

  return parts
    .join(" ")
    .replace(/<[^>]*>/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

/**
 * Wrap a feed body in the shell that clips it to a line budget and carries the
 * toggle. The host measures the result and reveals the toggle only when the
 * body actually overflows; the CSS contract lives beside `.prose-code`.
 */
function wrapCollapsible(html: string, labels: MarkdownLabels): string {
  return (
    `<div class="prose-collapse">` +
    `<div class="prose-collapse__body" data-prose-collapse>${html}</div>` +
    `<button type="button" class="prose-collapse__toggle" data-prose-action="body"` +
    ` data-expand-label="${escapeHtml(labels.expandBody ?? labels.expand)}"` +
    ` data-collapse-label="${escapeHtml(labels.collapseBody ?? labels.collapse)}"` +
    ` aria-expanded="false" hidden>${escapeHtml(labels.expandBody ?? labels.expand)}</button>` +
    `</div>`
  );
}

function cacheKey(
  source: string,
  labels: MarkdownLabels,
  profile: MarkdownProfile,
  collapse: boolean,
): string {
  return JSON.stringify([
    profile,
    collapse ? 1 : 0,
    labels.expand,
    labels.collapse,
    labels.expandBody ?? "",
    labels.collapseBody ?? "",
    labels.copy,
    labels.copied,
    labels.taskItem,
    source,
  ]);
}

/**
 * Render Markdown to safe HTML. Synchronous by design: the host paints final
 * line boxes immediately and reloads for syntax colours only when
 * `highlightPending` is true.
 *
 * `profile` picks the construct set and `collapse` wraps an `echo` body in the
 * clipped shell; it defaults to on for `echo` and off for `article`.
 */
export function renderMarkdown(
  source: string,
  labels: MarkdownLabels,
  options: MarkdownOptions = {},
): MarkdownRender {
  if (!source) return { html: "", highlightPending: false };

  const profile = options.profile ?? DEFAULT_PROFILE;
  const collapse = options.collapse ?? profile === "echo";

  const key = cacheKey(source, labels, profile, collapse);
  const cached = renderCache.get(key);
  if (cached !== undefined) {
    renderCache.delete(key);
    renderCache.set(key, cached);
    return { html: cached, highlightPending: false };
  }

  const instance = markdownByProfile[profile];
  const env: RenderEnv = { labels, highlightPending: false };
  const tokens = instance.parse(source, env);
  const body = instance.renderer.render(tokens, instance.options, env);
  const html = collapse ? wrapCollapsible(body, labels) : body;

  // An unhighlighted result must not be cached: the async pass re-renders the
  // same source once the highlighter chunk arrives.
  if (!env.highlightPending) {
    if (renderCache.size >= RENDER_CACHE_LIMIT) {
      const oldest = renderCache.keys().next().value;
      if (oldest !== undefined) renderCache.delete(oldest);
    }
    renderCache.set(key, html);
  }

  return { html, highlightPending: env.highlightPending };
}
