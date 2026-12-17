import { cn } from "@ech0/ui/cn";
import {
  isHighlighterReady,
  loadHighlighter,
  renderMarkdown,
  type MarkdownLabels,
  type MarkdownOptions,
  type MarkdownProfile,
} from "@ech0/markdown";
import { useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import type { KeyboardEvent, MouseEvent } from "react";
import { useTranslation } from "react-i18next";

const COPY_RESET_DELAY = 1800;

export interface MarkdownImage {
  src: string;
  alt: string;
  width?: number;
  height?: number;
}

export interface MarkdownContentProps {
  source: string;
  className?: string;
  /** Capture set. `echo` restricts headings, images, and tables. */
  profile?: MarkdownProfile;
  /** Clip a feed body to `--echo-collapse-lines`. Defaults to on for `echo`. */
  collapse?: boolean;
  /** Opens a rendered image; receives every image in this body and the clicked index. */
  onImageClick?: (images: readonly MarkdownImage[], index: number) => void;
}

function markdownImage(image: HTMLImageElement): MarkdownImage {
  const width = image.naturalWidth || Number(image.getAttribute("width")) || undefined;
  const height = image.naturalHeight || Number(image.getAttribute("height")) || undefined;
  return {
    src: image.getAttribute("src") || image.currentSrc || image.src,
    alt: image.alt,
    width,
    height,
  };
}

/**
 * The React adapter for `@ech0/markdown`. It owns the behaviours the pure
 * renderer cannot: reloading the lazy highlighter, measuring a clipped body so
 * the expand control appears only when it is needed, and handling the copy and
 * collapse controls emitted into the HTML.
 */
export function MarkdownContent({
  source,
  className,
  profile = "article",
  collapse,
  onImageClick,
}: MarkdownContentProps) {
  const { t } = useTranslation();
  const deferred = useDeferredValue(source);
  const timers = useRef(new Map<HTMLButtonElement, ReturnType<typeof setTimeout>>());
  const container = useRef<HTMLDivElement | null>(null);
  // The first slot is only a re-render trigger for the lazy highlighter.
  const [, setHighlightVersion] = useState(0);

  const labels = useMemo<MarkdownLabels>(
    () => ({
      expand: t("markdown.expand"),
      collapse: t("markdown.collapse"),
      expandBody: t("markdown.expandBody"),
      collapseBody: t("markdown.collapseBody"),
      copy: t("markdown.copy"),
      copied: t("markdown.copied"),
      taskItem: t("markdown.taskItem"),
    }),
    [t],
  );

  const options = useMemo<MarkdownOptions>(
    () => ({ profile, collapse }),
    [profile, collapse],
  );

  // Rendering is cached inside @ech0/markdown; `highlightVersion` exists only
  // to re-run this call after the lazy highlighter chunk arrives.
  const rendered = renderMarkdown(deferred, labels, options);

  useEffect(() => {
    if (!rendered.highlightPending || isHighlighterReady()) return;
    let cancelled = false;
    void loadHighlighter()
      .then(() => {
        if (!cancelled) setHighlightVersion((version) => version + 1);
      })
      .catch(() => {
        // Keep the unhighlighted HTML; the next render retries.
      });
    return () => {
      cancelled = true;
    };
  }, [rendered.highlightPending]);

  // The shell is always in the markup; only a body that actually overflows
  // earns the control. A resize re-runs the check, so a row that first lays
  // out while off screen still ends up correct when it scrolls in.
  useEffect(() => {
    const body = container.current?.querySelector<HTMLElement>("[data-prose-collapse]");
    const shell = body?.parentElement;
    if (!body || !shell) return;

    const measure = () => {
      if (shell.dataset.expanded === "true") return;
      const overflowing = body.scrollHeight > body.clientHeight + 1;
      shell.dataset.overflowing = overflowing ? "true" : "false";
      const toggle = shell.querySelector<HTMLButtonElement>('[data-prose-action="body"]');
      if (toggle) toggle.hidden = !overflowing;
    };

    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(body);
    return () => observer.disconnect();
  }, [rendered.html]);

  useEffect(
    () => () => {
      for (const timer of timers.current.values()) clearTimeout(timer);
      timers.current.clear();
    },
    [],
  );

  useEffect(() => {
    const root = container.current;
    if (!root) return;

    for (const image of root.querySelectorAll<HTMLImageElement>("img")) {
      if (!onImageClick) {
        delete image.dataset.lightbox;
        image.removeAttribute("tabindex");
        image.removeAttribute("role");
        image.removeAttribute("aria-haspopup");
        image.removeAttribute("aria-label");
        continue;
      }

      image.dataset.lightbox = "true";
      image.tabIndex = 0;
      image.setAttribute("role", "button");
      image.setAttribute("aria-haspopup", "dialog");
      image.setAttribute(
        "aria-label",
        image.alt ? `${t("markdown.openImage")}: ${image.alt}` : t("markdown.openImage"),
      );
    }
  }, [rendered.html, onImageClick, t]);

  function openImage(image: HTMLImageElement): boolean {
    if (!onImageClick) return false;
    const root = container.current;
    if (!root || !root.contains(image)) return false;

    const images = Array.from(root.querySelectorAll<HTMLImageElement>("img"));
    const index = images.indexOf(image);
    if (index < 0) return false;

    onImageClick(images.map(markdownImage), index);
    return true;
  }

  function handleKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key !== "Enter" && event.key !== " ") return;
    const target = event.target;
    if (!(target instanceof HTMLImageElement)) return;
    if (!openImage(target)) return;

    event.preventDefault();
    event.stopPropagation();
  }

  function handleClick(event: MouseEvent<HTMLDivElement>) {
    const target = event.target;
    if (!(target instanceof HTMLElement)) return;

    const image = target.closest<HTMLImageElement>("img");
    if (image && openImage(image)) {
      event.preventDefault();
      event.stopPropagation();
      return;
    }

    const bodyToggle = target.closest<HTMLButtonElement>('[data-prose-action="body"]');
    if (bodyToggle) {
      const shell = bodyToggle.closest<HTMLElement>(".prose-collapse");
      if (!shell) return;

      const expanded = shell.dataset.expanded !== "true";
      shell.dataset.expanded = expanded ? "true" : "false";
      bodyToggle.setAttribute("aria-expanded", String(expanded));
      bodyToggle.textContent = expanded
        ? (bodyToggle.dataset.collapseLabel ?? "")
        : (bodyToggle.dataset.expandLabel ?? "");
      if (!expanded) {
        shell.dataset.overflowing = "true";
        bodyToggle.hidden = false;
      }
      return;
    }

    const toggle = target.closest<HTMLButtonElement>('[data-prose-action="toggle"]');
    if (toggle) {
      const block = toggle.closest<HTMLElement>('[data-collapsible="true"]');
      if (!block) return;

      const collapsed = block.dataset.collapsed !== "false";
      block.dataset.collapsed = collapsed ? "false" : "true";
      toggle.setAttribute("aria-expanded", String(collapsed));
      toggle.textContent = collapsed
        ? (toggle.dataset.collapseLabel ?? "")
        : (toggle.dataset.expandLabel ?? "");
      return;
    }

    const copy = target.closest<HTMLButtonElement>('[data-prose-action="copy"]');
    if (!copy) return;

    const code = copy.closest(".prose-code")?.querySelector("pre code");
    const text = code?.textContent ?? "";
    const clipboard = navigator.clipboard;
    if (!text || !clipboard?.writeText) return;

    void clipboard
      .writeText(text)
      .then(() => {
        copy.textContent = copy.dataset.copiedLabel ?? "";
        copy.classList.add("is-copied");
        const previous = timers.current.get(copy);
        if (previous) clearTimeout(previous);
        timers.current.set(
          copy,
          setTimeout(() => {
            copy.textContent = copy.dataset.copyLabel ?? "";
            copy.classList.remove("is-copied");
            timers.current.delete(copy);
          }, COPY_RESET_DELAY),
        );
      })
      .catch(() => {
        // Clipboard access can be denied; leave the label unchanged.
      });
  }

  return (
    <div
      ref={container}
      className={cn("prose", className)}
      onClick={handleClick}
      onKeyDown={handleKeyDown}
      // The renderer runs with `html: false`, escapes text, and validates the
      // fence language token before it reaches this HTML string.
      dangerouslySetInnerHTML={{ __html: rendered.html }}
    />
  );
}
