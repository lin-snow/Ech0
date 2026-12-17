/**
 * The highlight.js languages the package registers. The list is plain data so
 * the main chunk can decide whether a fence will be highlighted without
 * pulling the highlighter itself into the bundle.
 */
export const REGISTERED_LANGUAGES = [
  "bash",
  "css",
  "diff",
  "go",
  "java",
  "javascript",
  "json",
  "markdown",
  "python",
  "rust",
  "scss",
  "sql",
  "typescript",
  "xml",
  "yaml",
] as const;

export type RegisteredLanguage = (typeof REGISTERED_LANGUAGES)[number];

const ALIASES: Readonly<Record<string, RegisteredLanguage>> = {
  sh: "bash",
  shell: "bash",
  js: "javascript",
  md: "markdown",
  py: "python",
  rs: "rust",
  ts: "typescript",
  html: "xml",
  yml: "yaml",
};

const REGISTERED: ReadonlySet<string> = new Set(REGISTERED_LANGUAGES);

// A fence info string is attacker-controlled and lands in a class attribute.
// Only a conservative token may be emitted; anything else drops the language.
const LANGUAGE_TOKEN = /^[A-Za-z0-9_+#.-]+$/;

/**
 * Read the first word of a fence info string and keep it only when it is a
 * conservative language token. `ts title="x"` yields `ts`.
 */
export function parseLanguageToken(info: string): string {
  const token = info.trim().split(/\s+/, 1)[0] ?? "";
  return LANGUAGE_TOKEN.test(token) ? token : "";
}

/** Resolve a fence language token to a registered highlight.js language. */
export function resolveLanguage(language: string): RegisteredLanguage | null {
  const normalized = language.toLowerCase();
  if (REGISTERED.has(normalized)) return normalized as RegisteredLanguage;
  return ALIASES[normalized] ?? null;
}
