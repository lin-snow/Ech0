import { useCallback, useRef, useState, type RefObject } from "react";
import {
  setHeading as setMarkdownHeading,
  type EditorSelection,
  type TextEdit,
} from "@/lib/markdown";

export type MarkdownHeading = "paragraph" | "h2" | "h3";

export interface MarkdownEditing {
  textareaRef: RefObject<HTMLTextAreaElement | null>;
  heading: MarkdownHeading;
  applyHeading: (next: MarkdownHeading) => void;
  applyTransform: (
    transform: (content: string, selection: EditorSelection) => TextEdit,
  ) => void;
  captureSelection: () => void;
  focusSelection: (range: EditorSelection) => void;
  selection: () => EditorSelection;
}

/**
 * Bind Markdown toolbar commands to a textarea. The caller owns the content
 * value and writes updates back through `onChange`; the hook keeps the last
 * selection so toolbar buttons act on what the user had selected.
 */
export function useMarkdownEditing({
  value,
  onChange,
  initialSelection,
}: {
  value: string;
  onChange: (content: string) => void;
  initialSelection?: EditorSelection;
}): MarkdownEditing {
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const selectionRef = useRef<EditorSelection>(
    initialSelection ?? { start: value.length, end: value.length },
  );
  const [heading, setHeading] = useState<MarkdownHeading>("paragraph");

  const captureSelection = useCallback(() => {
    const node = textareaRef.current;
    if (!node) return;
    selectionRef.current = { start: node.selectionStart, end: node.selectionEnd };
  }, []);

  const focusSelection = useCallback((range: EditorSelection) => {
    requestAnimationFrame(() => {
      const node = textareaRef.current;
      if (!node) return;
      node.focus();
      node.setSelectionRange(range.start, range.end);
      selectionRef.current = range;
    });
  }, []);

  const applyTransform = useCallback(
    (transform: (content: string, selection: EditorSelection) => TextEdit) => {
      const edit = transform(value, selectionRef.current);
      onChange(edit.content);
      focusSelection(edit.selection);
    },
    [value, onChange, focusSelection],
  );

  const applyHeading = useCallback(
    (next: MarkdownHeading) => {
      setHeading(next);
      const prefix = next === "paragraph" ? "" : next === "h2" ? "## " : "### ";
      applyTransform((content, selection) =>
        setMarkdownHeading(content, selection, prefix),
      );
    },
    [applyTransform],
  );

  const selection = useCallback(() => selectionRef.current, []);

  return {
    textareaRef,
    heading,
    applyHeading,
    applyTransform,
    captureSelection,
    focusSelection,
    selection,
  };
}
