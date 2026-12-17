import type { MouseEvent } from "react";

/**
 * True when the event landed on a control that carries its own behaviour.
 * Without this a clickable row would steal clicks from links, buttons, and
 * text fields.
 */
export function ownsClick(event: MouseEvent<HTMLElement>): boolean {
  const target = event.target;
  // Menus, dialogs, and their backdrops render in portals outside the row;
  // their clicks bubble through React but never belong to the row itself.
  if (!(target instanceof Node) || !event.currentTarget.contains(target)) return true;
  return (
    target instanceof Element &&
    target.closest("a, button, [role='menuitem'], [role='dialog'], input, textarea, select") != null
  );
}
