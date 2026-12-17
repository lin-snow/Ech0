/** Text the renderer injects into generated controls. */
export type MarkdownLabels = {
  expand: string;
  collapse: string;
  /** Label for the feed body toggle; falls back to `expand` when absent. */
  expandBody?: string;
  /** Label for collapsing an expanded feed body; falls back to `collapse`. */
  collapseBody?: string;
  copy: string;
  copied: string;
  taskItem: string;
};

/**
 * `article` renders every construct. `echo` renders only what a short post may
 * contain: headings become bold paragraphs, images become links, and tables
 * fall back to their source text.
 */
export type MarkdownProfile = "article" | "echo";

export type MarkdownOptions = {
  /** Capture set. Defaults to `article`. */
  profile?: MarkdownProfile;
  /**
   * Wrap the body in the clipped shell that carries the expand control.
   * Defaults to on for `echo` and off for `article`; a detail surface renders
   * the same `echo` profile with `collapse: false`.
   */
  collapse?: boolean;
};

/** Result of one render pass. */
export type MarkdownRender = {
  html: string;
  /** Fenced code exists that the lazy highlighter can still colour. */
  highlightPending: boolean;
};

/** @internal State threaded through markdown-it's parse and render passes. */
export type RenderEnv = {
  labels: MarkdownLabels;
  highlightPending: boolean;
};
