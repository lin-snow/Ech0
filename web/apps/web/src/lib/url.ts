/**
 * Only same-origin absolute paths are valid post-login targets. Rejecting
 * protocol-relative and backslash forms closes the common open-redirect
 * bypasses without needing to parse the URL.
 */
export function safeRedirect(value: string | undefined, fallback = "/"): string {
  if (!value) return fallback;
  if (!value.startsWith("/") || value.startsWith("//") || value.includes("\\")) {
    return fallback;
  }
  return value;
}
