import type { HomeSearch } from "@/pages/HomePage";

/**
 * The last home state seen by the timeline. A panel route mounts its own
 * reading surface behind the sheet, so it needs the tab the visitor left
 * behind without putting it in the panel's URL.
 */
let lastHomeSearch: HomeSearch = {};
let returnHref = "/";

export function rememberHomeSearch(search: HomeSearch): void {
  lastHomeSearch = { tab: search.tab };
}

export function homeBackgroundSearch(): HomeSearch {
  return lastHomeSearch;
}

/** Public member profiles open as a panel over whichever surface linked here. */
export function isProfilePath(pathname: string): boolean {
  return pathname.startsWith("/u/");
}

/** Panel destinations share one behaviour: they open over the timeline. */
export function isPanelPath(pathname: string): boolean {
  return (
    pathname === "/notifications" ||
    pathname === "/settings" ||
    pathname.startsWith("/settings/") ||
    isProfilePath(pathname)
  );
}

/** Remember where the visitor was before the first panel of the visit opened. */
export function rememberPanelReturn(href: string): void {
  returnHref = href;
}

/** The URL the panel's back control returns to. */
export function panelReturnHref(): string {
  return returnHref;
}

let closePanel: (() => void) | null = null;
let panelRoot: string | null = null;

/** The mounted sheet offers its exit animation; the navigation toggles it. */
export function registerPanelClose(root: string, close: () => void): () => void {
  closePanel = close;
  panelRoot = root;

  return () => {
    if (closePanel === close) {
      closePanel = null;
      panelRoot = null;
    }
  };
}

/**
 * Clicking the destination that is already open retracts the sheet instead of
 * navigating to the same URL. Returns false when a different panel should take
 * its place.
 */
export function togglePanel(root: string): boolean {
  if (!closePanel || panelRoot !== root) return false;
  closePanel();
  return true;
}
