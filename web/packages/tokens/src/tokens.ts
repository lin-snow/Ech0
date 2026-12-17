/**
 * Design token source.
 *
 * This file is the single source of truth for the runtime CSS variables and
 * the Tailwind theme mapping. `scripts/emit.ts` turns it into the two CSS
 * files under `generated/`, which are committed and freshness-checked in CI.
 *
 * A mode is a class on `<html>`: `light` or `dark`. Every theme carries the
 * same variable names, so components never branch on the theme. The `oklch`
 * maps carry wide-gamut overrides for browsers that support `oklch()`; the
 * base maps are the fallback and the only required values.
 *
 * The palette is Bonjour's: a near-white page in light mode and a #0c0c0c page
 * in dark mode, with graphite hairlines instead of surface fills. One blue
 * accent carries selection and primary actions. Hierarchy comes from
 * hairlines, spacing, and typography before colour.
 */

export type TokenMap = Record<string, string>;

/** Theme names, in the order their blocks are emitted. */
export const themeNames = ["light", "dark"] as const;

export type ThemeName = (typeof themeNames)[number];

/** Palette-independent tokens: typography and radii. Surfaces stay flat. */
export const foundation = {
  "--font-family-sans":
    '"Geist Variable", -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI Variable Text", "Segoe UI", "PingFang SC", "HarmonyOS Sans SC", "MiSans", "Hiragino Sans GB", "Microsoft YaHei UI", "Microsoft YaHei", "Noto Sans CJK SC", "Noto Sans", Roboto, "Helvetica Neue", Arial, ui-sans-serif, system-ui, sans-serif, "Apple Color Emoji", "Segoe UI Emoji", "Segoe UI Symbol", "Noto Color Emoji"',
  "--font-family-display":
    '"Iowan Old Style", "Palatino Linotype", Palatino, "Book Antiqua", "Songti SC", STSong, "Noto Serif SC", "Noto Serif", ui-serif, Georgia, serif',
  "--font-family-mono":
    '"Geist Mono Variable", ui-monospace, "SFMono-Regular", "JetBrains Mono", "SF Mono", "Cascadia Code", Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace',

  "--radius-xs": "0px",
  "--radius-sm": "0px",
  "--radius-md": "0px",
  "--radius-lg": "0px",
  // The interface is square end to end. Only identity marks (logos, avatars,
  // status dots) and the scrollbar thumb stay circular.
  "--radius-popup": "0px",
  "--radius-circle": "9999px",

  // The interface is flat: elevation comes from hairlines, never shadows.
  "--shadow-sm": "none",
  "--shadow-soft": "none",
  "--shadow-md": "none",
} satisfies TokenMap;

/** Wide-gamut overrides for {@link foundation}. */
export const foundationOklch = {
  "--shadow-sm": "none",
  "--shadow-soft": "none",
  "--shadow-md": "none",
} satisfies TokenMap;

/** The semantic palette. Both themes share this key set. */
export const themes = {
  light: {
    "--selection-text": "#ffffff",
    "--selection-bg": "#000000",

    "--chrome": "#f9f9f9",
    "--bg-canvas": "#f9f9f9",
    "--bg-surface": "#ffffff",
    "--bg-muted": "#f4f4f5",
    "--bg-hover": "#f0f0f0",
    "--text-primary": "#000000",
    "--text-secondary": "#555555",
    "--text-muted": "#71717a",
    "--text-on-accent": "#ffffff",
    "--border-subtle": "#e4e4e7",
    "--border-strong": "#d4d4d8",
    "--border-divider": "#0000001a",
    "--accent": "#000000",
    "--accent-strong": "#262626",
    "--accent-soft": "#f2f2f2",
    "--danger": "#d92d20",
    "--success": "#12805c",
    "--focus-ring": "rgb(0 0 0 / 45%)",

    "--nav-active-bg": "#f4f4f5",
    "--overlay-strong": "rgb(0 0 0 / 42%)",
    // A panel dims the reading surface without turning it into a dark modal.
    "--overlay-soft": "rgb(0 0 0 / 12%)",
    "--overlay-ink": "#ffffff",
    "--viewer-control": "rgb(0 0 0 / 72%)",
    "--viewer-control-hover": "rgb(0 0 0 / 86%)",
    "--live-badge-bg": "rgb(255 255 255 / 72%)",
    "--live-badge-ink": "rgb(28 28 30)",
    "--scrollbar-thumb": "rgb(0 0 0 / 14%)",

    "--filter-search-shell-bg": "#f2f2f7",
    "--filter-search-input-border": "rgb(228 228 231 / 70%)",
  },
  dark: {
    "--selection-text": "#000000",
    "--selection-bg": "#ffffff",

    "--chrome": "#000000",
    "--bg-canvas": "#0a0a0a",
    "--bg-surface": "#0a0a0a",
    "--bg-muted": "#141414",
    "--bg-hover": "rgb(255 255 255 / 8%)",
    "--text-primary": "#ffffff",
    "--text-secondary": "#b0b0b8",
    "--text-muted": "#a1a1aa",
    "--text-on-accent": "#000000",
    "--border-subtle": "#2e2e2e",
    "--border-strong": "#52525b",
    "--border-divider": "#ffffff1a",
    "--accent": "#ffffff",
    "--accent-strong": "#e6e6e6",
    "--accent-soft": "#1f1f22",
    "--danger": "#ff453a",
    "--success": "#30d158",
    "--focus-ring": "rgb(255 255 255 / 55%)",

    "--nav-active-bg": "#171717",
    "--overlay-strong": "rgb(0 0 0 / 60%)",
    "--overlay-soft": "rgb(0 0 0 / 55%)",
    "--overlay-ink": "#ffffff",
    "--viewer-control": "rgb(255 255 255 / 12%)",
    "--viewer-control-hover": "rgb(255 255 255 / 24%)",
    "--live-badge-bg": "rgb(255 255 255 / 72%)",
    "--live-badge-ink": "rgb(28 28 30)",
    "--scrollbar-thumb": "rgb(255 255 255 / 16%)",

    "--filter-search-shell-bg": "#141414",
    "--filter-search-input-border": "rgb(63 63 70 / 60%)",
  },
} satisfies Record<ThemeName, TokenMap>;

/**
 * Bonjour's palette is defined in sRGB. The wide-gamut block repeats it
 * verbatim so the exact values survive token generation.
 */
export const oklch = themes;

/** The `color-scheme` declaration for each theme. */
export const colorScheme = {
  light: "light",
  dark: "dark",
} satisfies Record<ThemeName, "light" | "dark">;

/**
 * Tailwind's theme mapping.
 *
 * `static` values do not change per theme. `inline` binds utilities to the
 * live runtime variables, so one utility class works in every mode; Tailwind
 * must not copy the value at build time. Keep every `var(--…)` reference in
 * `inline` backed by a token above.
 */
export const tailwindTheme = {
  static: {
    // Type scale. Sizes are named for the role they play, not for their rem
    // value, so a surface states what the text is for. Line-height travels
    // with the size; `text-feed` without a matching leading is a mistake.
    "--text-micro": "0.6875rem",
    "--text-micro--line-height": "1.4",
    "--text-meta": "0.75rem",
    "--text-meta--line-height": "1.4",
    "--text-compact": "0.875rem",
    "--text-compact--line-height": "1.5",
    "--text-feed": "0.9375rem",
    "--text-feed--line-height": "1.45",
    "--text-reading": "1rem",
    "--text-reading--line-height": "1.75",
    "--text-title": "1.25rem",
    "--text-title--line-height": "1.3",
    "--tracking-meta": "0.02em",
    "--radius-media": "0.75rem",
    "--radius-viewer": "1rem",
    // Echo measurements that cannot be expressed as a utility: a clamped strip
    // height, a reading measure, and the line budget of a collapsed body.
    "--echo-media-height": "clamp(180px, 72vw, 280px)",
    "--echo-measure": "40rem",
    "--echo-collapse-lines": "10",
    "--spacing-2xs": "0.125rem",
    // The three fixed frames of an Echo row: the avatar, the action step, and
    // the action row's height. They are not on the 4px scale.
    "--spacing-avatar": "2.5rem",
    "--spacing-avatar-column": "2.75rem",
    "--spacing-action": "2.25rem",
    "--spacing-action-row": "2rem",
    "--spacing-xs": "0.25rem",
    "--spacing-sm": "0.5rem",
    "--spacing-md": "0.75rem",
    "--spacing-lg": "1rem",
    "--spacing-xl": "1.5rem",
    "--spacing-2xl": "2rem",

    "--tracking-ui": "-0.006em",
    "--tracking-title": "-0.02em",

    "--ease-standard": "cubic-bezier(0.2, 0, 0, 1)",
    "--ease-snap": "cubic-bezier(0, 0.1, 0, 1)",
    "--default-transition-duration": "160ms",
    "--default-transition-timing-function": "var(--ease-standard)",
  },
  inline: {
    "--color-on-accent": "var(--text-on-accent)",
    "--color-overlay": "var(--overlay-strong)",
    "--color-overlay-soft": "var(--overlay-soft)",
    "--color-overlay-ink": "var(--overlay-ink)",
    "--color-viewer-control": "var(--viewer-control)",
    "--color-viewer-control-hover": "var(--viewer-control-hover)",
    "--color-live-badge": "var(--live-badge-bg)",
    "--color-live-badge-ink": "var(--live-badge-ink)",
    "--color-focus": "var(--focus-ring)",

    "--radius-control": "0px",
    "--radius-panel": "var(--radius-popup)",
    "--radius-action": "0px",
    "--radius-pill": "9999px",

    "--shadow-card": "var(--shadow-soft)",
    "--shadow-popover": "var(--shadow-md)",

    "--font-sans": "var(--font-family-sans)",
    "--font-display": "var(--font-family-display)",
    "--font-mono": "var(--font-family-mono)",

    "--color-page": "var(--bg-canvas)",
    "--color-chrome": "var(--chrome)",
    "--color-surface": "var(--bg-surface)",
    "--color-soft": "var(--bg-muted)",
    "--color-hover": "var(--bg-hover)",
    "--color-ink": "var(--text-primary)",
    "--color-ink-2": "var(--text-secondary)",
    "--color-muted": "var(--text-muted)",
    "--color-line": "var(--border-subtle)",
    "--color-line-strong": "var(--border-strong)",
    "--color-accent": "var(--accent)",
    "--color-accent-strong": "var(--accent-strong)",
    "--color-accent-soft": "var(--accent-soft)",
    "--color-danger": "var(--danger)",
    "--color-success": "var(--success)",
  },
} satisfies { static: TokenMap; inline: TokenMap };
