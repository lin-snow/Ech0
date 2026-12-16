function parseHttp(value: string): URL | null {
  try {
    const parsed = new URL(value);
    return parsed.protocol === "http:" || parsed.protocol === "https:" ? parsed : null;
  } catch {
    return null;
  }
}

/** Returns an absolute http(s) URL, or `null` for anything else. */
export function httpUrl(value: string): string | null {
  return parseHttp(value.trim())?.toString() ?? null;
}

/**
 * Same as `httpUrl`, but accepts an operator-written host without a scheme and
 * treats it as https.
 */
export function absoluteHttpUrl(value: string): string | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  const hasScheme = /^[a-z][a-z\d+.-]*:/i.test(trimmed);
  return parseHttp(hasScheme ? trimmed : `https://${trimmed}`)?.toString() ?? null;
}

/** The display host for a URL; falls back to the trimmed input. */
export function hostLabel(value: string): string {
  const parsed = parseHttp(value.trim());
  if (!parsed) return value.trim();
  return parsed.hostname.replace(/^www\./i, "");
}
