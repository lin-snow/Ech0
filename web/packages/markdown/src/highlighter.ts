type HighlightFn = (code: string, language: string) => string | null;

let highlightFn: HighlightFn | null = null;
let loading: Promise<void> | null = null;

/** Whether the lazy highlight chunk has registered its languages. */
export function isHighlighterReady(): boolean {
  return highlightFn !== null;
}

/** @internal Highlight code with the loaded highlighter, or null when absent. */
export function highlightCode(code: string, language: string): string | null {
  return highlightFn?.(code, language) ?? null;
}

/** @internal Publish the highlighter once the lazy chunk has loaded. */
export function setHighlightFn(fn: HighlightFn): void {
  highlightFn = fn;
}

/**
 * Load the highlighter chunk once. A failed load clears the memo so a later
 * call can retry; callers should keep the unhighlighted HTML on failure.
 */
export function loadHighlighter(): Promise<void> {
  if (highlightFn) return Promise.resolve();

  loading ??= import("./highlight")
    .then((module) => {
      module.registerHighlighter();
      if (!highlightFn) {
        throw new Error("markdown: highlighter did not register");
      }
    })
    .catch((error: unknown) => {
      loading = null;
      throw error;
    });

  return loading;
}
