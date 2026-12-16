import { useSyncExternalStore } from "react";
import { readStorage, writeStorage } from "@/lib/storage";

export type ThemeMode = "light" | "dark";

const STORAGE_KEY = "themeMode";
const MODES: readonly ThemeMode[] = ["light", "dark"];
const THEME_COLOR: Record<ThemeMode, string> = {
  light: "#f5f3ee",
  dark: "#0c0c0c",
};
const listeners = new Set<() => void>();

function isThemeMode(value: string | null): value is ThemeMode {
  return value === "light" || value === "dark";
}

function readMode(): ThemeMode {
  const stored = readStorage(STORAGE_KEY);
  return isThemeMode(stored) ? stored : "light";
}

let mode: ThemeMode = readMode();

export function getThemeMode(): ThemeMode {
  return mode;
}

/** Keep the class, the UA color scheme and the mobile status bar in step. */
export function applyTheme(): void {
  if (typeof document === "undefined") return;
  const root = document.documentElement;
  root.classList.remove(...MODES);
  root.classList.add(mode);
  root.style.colorScheme = mode;
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", THEME_COLOR[mode]);
}

function emit(): void {
  for (const listener of listeners) listener();
}

export function setThemeMode(next: ThemeMode): void {
  mode = next;
  writeStorage(STORAGE_KEY, next);
  applyTheme();
  emit();
}

/** Light ⇄ dark, the order of the home header's toggle. */
export function toggleThemeMode(): void {
  setThemeMode(mode === "dark" ? "light" : "dark");
}

/** Applies a `storage` event from another tab; unrelated keys are ignored. */
export function syncThemeFromStorage(event: StorageEvent): void {
  if (event.key !== STORAGE_KEY) return;
  mode = readMode();
  applyTheme();
  emit();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useTheme() {
  const current = useSyncExternalStore(subscribe, getThemeMode, getThemeMode);

  return { mode: current, setMode: setThemeMode, toggle: toggleThemeMode };
}
