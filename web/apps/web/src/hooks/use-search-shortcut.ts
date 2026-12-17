import { useEffect, type RefObject } from "react";

/**
 * Focus a search field from anywhere on the page with ⌘K or Ctrl+K, matching
 * the shortcut the previous client used. Existing text is selected so typing
 * replaces the query instead of appending to it.
 */
export function useSearchShortcut(ref: RefObject<HTMLInputElement | null>) {
  useEffect(() => {
    const handleKeydown = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== "k") return;
      if (!(event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey) return;
      const input = ref.current;
      if (!input) return;
      event.preventDefault();
      input.focus();
      input.select();
    };

    window.addEventListener("keydown", handleKeydown);
    return () => window.removeEventListener("keydown", handleKeydown);
  }, [ref]);
}
