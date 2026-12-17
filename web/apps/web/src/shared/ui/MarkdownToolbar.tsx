import { Menu, MenuContent, MenuItem, MenuTrigger } from "@ech0/ui/menu";
import {
  Bold,
  ChevronDown,
  Code2,
  ImagePlus,
  Italic,
  Link2,
  List,
  ListOrdered,
  Quote,
  Smile,
} from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import {
  insertLink,
  insertText,
  toggleBulletList,
  toggleOrderedList,
  toggleQuote,
  wrapSelection,
} from "@/lib/markdown";
import type { MarkdownEditing } from "@/lib/useMarkdownEditing";

const TOOL_BUTTON =
  "inline-flex size-8 shrink-0 items-center justify-center border-0 bg-transparent text-[var(--text-muted)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-40";

const EMOJI = ["😀", "😂", "🥳", "❤️", "🔥", "✨", "👍", "🙏", "👀", "💡"];

export interface MarkdownToolbarProps {
  editor: MarkdownEditing;
  children?: ReactNode;
  onInsertImage?: () => void;
  imageDisabled?: boolean;
  className?: string;
}

/**
 * Formatting controls shared by the article studio and the echo editor.
 * Callers own content state through `editor`, and may append their own
 * controls (tags, visibility, word count) as children.
 */
export function MarkdownToolbar({
  editor,
  children,
  onInsertImage,
  imageDisabled = false,
  className = "",
}: MarkdownToolbarProps) {
  const { t } = useTranslation();
  const { heading, applyHeading, applyTransform } = editor;

  return (
    <div
      className={`flex shrink-0 flex-wrap items-center gap-0.5 border-b border-[var(--border-subtle)] px-md py-2 ${className}`}
    >
      <button
        type="button"
        title={t("articles.studio.bold")}
        aria-label={t("articles.studio.bold")}
        className={TOOL_BUTTON}
        onClick={() =>
          applyTransform((content, selection) =>
            wrapSelection(content, selection, "**"),
          )
        }
      >
        <Bold className="size-4" />
      </button>
      <button
        type="button"
        title={t("articles.studio.italic")}
        aria-label={t("articles.studio.italic")}
        className={TOOL_BUTTON}
        onClick={() =>
          applyTransform((content, selection) =>
            wrapSelection(content, selection, "*"),
          )
        }
      >
        <Italic className="size-4" />
      </button>
      <button
        type="button"
        title={t("articles.studio.code")}
        aria-label={t("articles.studio.code")}
        className={TOOL_BUTTON}
        onClick={() =>
          applyTransform((content, selection) =>
            wrapSelection(content, selection, "`"),
          )
        }
      >
        <Code2 className="size-4" />
      </button>

      <span className="mx-1 h-4 w-px shrink-0 bg-[var(--border-subtle)]" />

      <Menu>
        <MenuTrigger
          render={
            <button
              type="button"
              className="inline-flex h-8 shrink-0 items-center gap-1 border-0 bg-transparent px-2 text-xs text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
            />
          }
        >
          <span>
            {t(
              heading === "h2"
                ? "articles.studio.heading2"
                : heading === "h3"
                  ? "articles.studio.heading3"
                  : "articles.studio.paragraph",
            )}
          </span>
          <ChevronDown className="size-3.5 text-[var(--text-muted)]" />
        </MenuTrigger>
        <MenuContent side="bottom" align="start" className="w-40">
          <MenuItem onClick={() => applyHeading("paragraph")}>
            {t("articles.studio.paragraph")}
          </MenuItem>
          <MenuItem onClick={() => applyHeading("h2")}>
            {t("articles.studio.heading2")}
          </MenuItem>
          <MenuItem onClick={() => applyHeading("h3")}>
            {t("articles.studio.heading3")}
          </MenuItem>
        </MenuContent>
      </Menu>

      <span className="mx-1 h-4 w-px shrink-0 bg-[var(--border-subtle)]" />

      <button
        type="button"
        title={t("articles.studio.quote")}
        aria-label={t("articles.studio.quote")}
        className={TOOL_BUTTON}
        onClick={() => applyTransform(toggleQuote)}
      >
        <Quote className="size-4" />
      </button>
      <button
        type="button"
        title={t("articles.studio.bulletList")}
        aria-label={t("articles.studio.bulletList")}
        className={TOOL_BUTTON}
        onClick={() => applyTransform(toggleBulletList)}
      >
        <List className="size-4" />
      </button>
      <button
        type="button"
        title={t("articles.studio.orderedList")}
        aria-label={t("articles.studio.orderedList")}
        className={TOOL_BUTTON}
        onClick={() => applyTransform(toggleOrderedList)}
      >
        <ListOrdered className="size-4" />
      </button>
      <button
        type="button"
        title={t("articles.studio.link")}
        aria-label={t("articles.studio.link")}
        className={TOOL_BUTTON}
        onClick={() => applyTransform(insertLink)}
      >
        <Link2 className="size-4" />
      </button>
      {onInsertImage ? (
        <button
          type="button"
          title={t("articles.studio.insertImage")}
          aria-label={t("articles.studio.insertImage")}
          className={TOOL_BUTTON}
          disabled={imageDisabled}
          onClick={onInsertImage}
        >
          <ImagePlus className="size-4" />
        </button>
      ) : null}

      <Menu>
        <MenuTrigger
          render={
            <button
              type="button"
              title={t("articles.studio.emoji")}
              aria-label={t("articles.studio.emoji")}
              className={TOOL_BUTTON}
            />
          }
        >
          <Smile className="size-4" />
        </MenuTrigger>
        <MenuContent side="bottom" align="start" className="grid w-56 grid-cols-5 gap-1 p-2">
          {EMOJI.map((emoji) => (
            <MenuItem
              key={emoji}
              className="flex size-8 items-center justify-center p-0 text-base"
              onClick={() =>
                applyTransform((content, selection) =>
                  insertText(content, selection, emoji),
                )
              }
            >
              {emoji}
            </MenuItem>
          ))}
        </MenuContent>
      </Menu>

      {children}
    </div>
  );
}
