import { readStorage, writeStorage } from "@/lib/storage";

export const SUPPORTED_LOCALES = ["zh-CN", "en-US"] as const;

export type AppLocale = (typeof SUPPORTED_LOCALES)[number];

export const DEFAULT_LOCALE: AppLocale = "zh-CN";

export const FALLBACK_LOCALE: AppLocale = "en-US";

const STORAGE_KEY = "ech0:locale";

export const LOCALE_ENDONYMS: Record<AppLocale, string> = {
  "zh-CN": "简体中文",
  "en-US": "English",
};

function isSupported(value: string): value is AppLocale {
  return (SUPPORTED_LOCALES as readonly string[]).includes(value);
}

/** Matches an exact tag first, then its base language (`en-GB` → `en-US`). */
function matchLocale(tag: string): AppLocale | undefined {
  if (isSupported(tag)) return tag;
  const base = tag.split("-")[0];
  return SUPPORTED_LOCALES.find((locale) => locale.split("-")[0] === base);
}

export function detectLocale(): AppLocale {
  const stored = readStorage(STORAGE_KEY);
  if (stored && isSupported(stored)) return stored;

  if (typeof navigator === "undefined") return DEFAULT_LOCALE;

  const candidates = navigator.languages?.length ? navigator.languages : [navigator.language];
  for (const tag of candidates) {
    const hit = matchLocale(tag);
    if (hit) return hit;
  }

  return DEFAULT_LOCALE;
}

export function persistLocale(locale: string): void {
  if (isSupported(locale)) writeStorage(STORAGE_KEY, locale);
}
