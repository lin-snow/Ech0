import hljs from "highlight.js/lib/core";
import bash from "highlight.js/lib/languages/bash";
import css from "highlight.js/lib/languages/css";
import diff from "highlight.js/lib/languages/diff";
import go from "highlight.js/lib/languages/go";
import java from "highlight.js/lib/languages/java";
import javascript from "highlight.js/lib/languages/javascript";
import json from "highlight.js/lib/languages/json";
import markdownLanguage from "highlight.js/lib/languages/markdown";
import python from "highlight.js/lib/languages/python";
import rust from "highlight.js/lib/languages/rust";
import scss from "highlight.js/lib/languages/scss";
import sql from "highlight.js/lib/languages/sql";
import typescript from "highlight.js/lib/languages/typescript";
import xml from "highlight.js/lib/languages/xml";
import yaml from "highlight.js/lib/languages/yaml";

import { setHighlightFn } from "./highlighter";
import { REGISTERED_LANGUAGES, type RegisteredLanguage } from "./languages";

type LanguageModule = typeof bash;

const MODULES: Readonly<Record<RegisteredLanguage, LanguageModule>> = {
  bash,
  css,
  diff,
  go,
  java,
  javascript,
  json,
  markdown: markdownLanguage,
  python,
  rust,
  scss,
  sql,
  typescript,
  xml,
  yaml,
};

let registered = false;

/**
 * Register the bundled language subset and publish the synchronous highlight
 * function. Called once by the lazy chunk; never imported from the main entry.
 */
export function registerHighlighter(): void {
  if (registered) return;
  registered = true;

  for (const language of REGISTERED_LANGUAGES) {
    hljs.registerLanguage(language, MODULES[language]);
  }

  setHighlightFn((code, language) => {
    if (!hljs.getLanguage(language)) return null;
    try {
      return hljs.highlight(code, { language, ignoreIllegals: true }).value;
    } catch {
      return null;
    }
  });
}
