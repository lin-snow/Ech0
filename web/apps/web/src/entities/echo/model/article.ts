import { markdownToPlainText } from "@ech0/markdown";

/** The default Article preview length, counted in code points. */
export const ARTICLE_EXCERPT_LIMIT = 160;

const SENTENCE_BOUNDARY_MIN_RATIO = 0.5;
const CJK = /[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uac00-\ud7af]/;
const WORD_CHAR = /[\p{L}\p{N}]/u;

function isSentenceBoundary(chars: readonly string[], index: number): boolean {
  const char = chars[index];
  if (char === "。" || char === "！" || char === "？") return true;
  if (char === "." || char === "!" || char === "?") {
    const next = chars[index + 1];
    return next === undefined || /\s/.test(next);
  }
  return false;
}

function clipExcerpt(text: string, limit: number): string {
  const chars = Array.from(text);
  if (chars.length <= limit) return text;

  const floor = Math.floor(limit * SENTENCE_BOUNDARY_MIN_RATIO);
  for (let index = limit - 1; index >= floor; index -= 1) {
    if (isSentenceBoundary(chars, index)) {
      return chars.slice(0, index + 1).join("").trimEnd();
    }
  }

  let cut = -1;
  for (let index = limit - 1; index >= floor; index -= 1) {
    if (/\s/.test(chars[index] ?? "")) {
      cut = index;
      break;
    }
  }
  if (cut === -1) cut = limit;

  const head = chars.slice(0, cut).join("").trimEnd();
  return head.endsWith("…") ? head : `${head}…`;
}

/**
 * The timeline's Article preview: Markdown reduced to plain text, then clipped
 * near `limit` code points at the last sentence boundary when one fits.
 */
export function articleExcerpt(source: string, limit = ARTICLE_EXCERPT_LIMIT): string {
  return clipExcerpt(markdownToPlainText(source), limit);
}

/**
 * Reading time in minutes at 300 CJK characters or 200 words per minute.
 * Code blocks, images, and HTML tags do not contribute; it is at least one.
 */
export function readingMinutes(source: string): number {
  const text = markdownToPlainText(source);
  let cjk = 0;
  let words = 0;
  let inWord = false;

  for (const char of text) {
    if (CJK.test(char)) {
      cjk += 1;
      inWord = false;
    } else if (WORD_CHAR.test(char)) {
      if (!inWord) words += 1;
      inWord = true;
    } else {
      inWord = false;
    }
  }

  return Math.max(1, Math.ceil(cjk / 300 + words / 200));
}
