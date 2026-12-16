const formatters = new Map<string, Intl.DateTimeFormat>();

function formatter(locale: string, options: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const key = `${locale}:${JSON.stringify(options)}`;
  const cached = formatters.get(key);
  if (cached) return cached;

  const created = new Intl.DateTimeFormat(locale, options);
  formatters.set(key, created);
  return created;
}

function parse(value: string): Date | null {
  if (!value) return null;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

/** A short reading label: `Mar 8` / `3月8日`. */
export function formatDay(value: string, locale: string): string {
  const date = parse(value);
  if (!date) return value;
  return formatter(locale, { month: "short", day: "numeric" }).format(date);
}

/** The full timestamp used for `title` and detail metadata. */
export function formatDateTime(value: string, locale: string): string {
  const date = parse(value);
  if (!date) return value;
  return formatter(locale, { dateStyle: "medium", timeStyle: "short" }).format(date);
}

const relativeFormatters = new Map<string, Intl.RelativeTimeFormat>();

const RELATIVE_UNITS: ReadonlyArray<[Intl.RelativeTimeFormatUnit, number]> = [
  ["year", 31_536_000],
  ["month", 2_592_000],
  ["week", 604_800],
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
  ["second", 1],
];

/** A short relative label: `2 weeks ago` / `2周前`. */
export function formatRelativeTime(value: string, locale: string): string {
  const date = parse(value);
  if (!date) return value;

  let relative = relativeFormatters.get(locale);
  if (!relative) {
    relative = new Intl.RelativeTimeFormat(locale, { numeric: "always" });
    relativeFormatters.set(locale, relative);
  }

  const seconds = Math.round((date.getTime() - Date.now()) / 1000);
  const magnitude = Math.abs(seconds);
  for (const [unit, unitSeconds] of RELATIVE_UNITS) {
    if (magnitude >= unitSeconds || unit === "second") {
      return relative.format(Math.round(seconds / unitSeconds), unit);
    }
  }
  return relative.format(0, "second");
}

/** Human-readable byte size for file attachments. */
export function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"] as const;
  let size = value;
  let unit = 0;
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024;
    unit += 1;
  }
  const rounded = size >= 10 || unit === 0 ? Math.round(size) : size.toFixed(1);
  return `${rounded} ${units[unit]}`;
}
