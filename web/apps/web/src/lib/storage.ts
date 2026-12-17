/**
 * localStorage is an untrusted, optional boundary: private mode, disabled
 * storage, and quota errors all throw. Preferences are conveniences, so a
 * failure must never prevent the app from rendering.
 */
export function readStorage(key: string): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function writeStorage(key: string, value: string): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // A lost preference is preferable to a failed render.
  }
}
