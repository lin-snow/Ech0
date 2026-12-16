import { fileReference } from "@/lib/fileReference";

export interface EditorSelection {
  start: number;
  end: number;
}

export interface TextEdit {
  content: string;
  selection: EditorSelection;
}

function lineBounds(content: string, start: number, end: number) {
  const lineStart = content.lastIndexOf("\n", Math.max(0, start - 1)) + 1;
  const nextBreak = content.indexOf("\n", end);
  const lineEnd = nextBreak === -1 ? content.length : nextBreak;
  return { lineStart, lineEnd };
}

export function wrapSelection(
  content: string,
  selection: EditorSelection,
  open: string,
  close = open,
): TextEdit {
  const selected = content.slice(selection.start, selection.end);
  const next =
    content.slice(0, selection.start) +
    open +
    selected +
    close +
    content.slice(selection.end);
  return {
    content: next,
    selection: {
      start: selection.start + open.length,
      end: selection.start + open.length + selected.length,
    },
  };
}

const HEADING = /^#{1,6}\s+/;
const QUOTE = /^>\s?/;
const BULLET = /^[-*+]\s+/;
const ORDERED = /^\d+\.\s+/;

export function setHeading(content: string, selection: EditorSelection, prefix: string): TextEdit {
  const { lineStart, lineEnd } = lineBounds(content, selection.start, selection.end);
  const block = content.slice(lineStart, lineEnd);
  const transformed = block
    .split("\n")
    .map((line) => (line.trim() === "" ? line : `${prefix}${line.replace(HEADING, "")}`))
    .join("\n");
  return {
    content: content.slice(0, lineStart) + transformed + content.slice(lineEnd),
    selection: { start: lineStart, end: lineStart + transformed.length },
  };
}

function toggleLines(
  content: string,
  selection: EditorSelection,
  pattern: RegExp,
  prefixFor: (index: number) => string,
): TextEdit {
  const { lineStart, lineEnd } = lineBounds(content, selection.start, selection.end);
  const lines = content.slice(lineStart, lineEnd).split("\n");
  const nonEmpty = lines.filter((line) => line.trim() !== "");
  const allPrefixed = nonEmpty.length > 0 && nonEmpty.every((line) => pattern.test(line));
  let ordinal = 0;
  const transformed = lines
    .map((line) => {
      if (line.trim() === "") return line;
      if (allPrefixed) return line.replace(pattern, "");
      const prefix = prefixFor(ordinal);
      ordinal += 1;
      return `${prefix}${line}`;
    })
    .join("\n");
  return {
    content: content.slice(0, lineStart) + transformed + content.slice(lineEnd),
    selection: { start: lineStart, end: lineStart + transformed.length },
  };
}

export function toggleQuote(content: string, selection: EditorSelection): TextEdit {
  return toggleLines(content, selection, QUOTE, () => "> ");
}

export function toggleBulletList(content: string, selection: EditorSelection): TextEdit {
  return toggleLines(content, selection, BULLET, () => "- ");
}

export function toggleOrderedList(content: string, selection: EditorSelection): TextEdit {
  return toggleLines(content, selection, ORDERED, (index) => `${index + 1}. `);
}

export function insertLink(content: string, selection: EditorSelection): TextEdit {
  const selected = content.slice(selection.start, selection.end);
  const url = "https://";
  const snippet = selected ? `[${selected}](${url})` : `[](${url})`;
  const urlStart = selection.start + snippet.indexOf(`(${url})`) + 1;
  return {
    content: content.slice(0, selection.start) + snippet + content.slice(selection.end),
    selection: { start: urlStart, end: urlStart + url.length },
  };
}

export function insertText(
  content: string,
  selection: EditorSelection,
  text: string,
): TextEdit {
  const next = content.slice(0, selection.start) + text + content.slice(selection.end);
  const cursor = selection.start + text.length;
  return { content: next, selection: { start: cursor, end: cursor } };
}

function escapeAlt(value: string): string {
  return value.replace(/\s+/g, " ").trim().replace(/[\\[\]]/g, "\\$&");
}

export interface ImageReference {
  fileId: string;
  alt: string;
}

/**
 * Insert one or more stored file images at the selection. Every image stands
 * as its own paragraph, and the cursor lands after the last one.
 */
export function insertImages(
  content: string,
  selection: EditorSelection,
  images: readonly ImageReference[],
): TextEdit {
  if (images.length === 0) return { content, selection };
  const before = content.slice(0, selection.start);
  const after = content.slice(selection.end);
  const lead =
    before.length === 0 || before.endsWith("\n\n") ? "" : before.endsWith("\n") ? "\n" : "\n\n";
  const trail =
    after.length === 0 || after.startsWith("\n\n") ? "" : after.startsWith("\n") ? "\n" : "\n\n";
  const body = images
    .map((image) => `![${escapeAlt(image.alt)}](${fileReference(image.fileId)})`)
    .join("\n\n");
  const snippet = `${lead}${body}${trail}`;
  const next = before + snippet + after;
  const cursor = before.length + snippet.length;
  return { content: next, selection: { start: cursor, end: cursor } };
}

