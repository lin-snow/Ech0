import { clsx, type ClassValue } from "clsx";
import { extendTailwindMerge } from "tailwind-merge";

/**
 * The token scale is named, not numeric (`p-md`, not `p-4`). tailwind-merge
 * ships Tailwind's default scales only, so the named values this workspace
 * uses must be registered or consumer overrides silently stop merging.
 */
const twMerge = extendTailwindMerge({
  extend: {
    theme: {
      spacing: ["2xs", "xs", "sm", "md", "lg", "xl", "2xl", "avatar", "avatar-column"],
      text: ["micro", "meta", "compact", "feed", "reading", "title"],
      radius: ["control", "panel", "pill"],
      shadow: ["card", "popover"],
      ease: ["standard"],
    },
  },
});

/** Join class names and resolve conflicting utilities. */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}
