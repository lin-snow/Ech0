# @ech0/tokens

The design token contract: runtime CSS variables plus the Tailwind theme
mapping that binds utilities to them.

## Source of truth

`src/tokens.ts` defines everything. `scripts/emit.ts` generates two committed
files:

| Output                         | Purpose                                           |
| ------------------------------ | ------------------------------------------------- |
| `generated/tokens.css`         | Runtime variables and the `light` / `dark` blocks |
| `generated/tailwind-theme.css` | `@theme` and `@theme inline` mappings             |

Do not edit the generated files. Change `src/tokens.ts`, then run:

```sh
pnpm --filter @ech0/tokens build
```

`pnpm --filter @ech0/tokens check` fails when the committed output is stale.
CI runs it before the app builds.

## Usage

An app entry stylesheet imports both files, then Tailwind:

```css
@import "tailwindcss";
@import "@ech0/tokens/style.css" layer(theme);
@import "@ech0/tokens/tailwind-theme.css";

@source "../../../packages/ui/src/**/*.{ts,tsx}";
```

The theme is a class on `<html>`: `light` or `dark`. Both define the same
variable names, so components never branch on the theme. Dark surfaces are
neutral graphite over a `#0c0c0c` canvas; the background is never brown.

## Rules

- A component reads Tailwind utilities (`text-ink`, `bg-surface`, `rounded-panel`)
  or the runtime variables (`var(--accent)`). It never invents a palette value.
- Add a new semantic token to **every** theme in `themes`, plus an `oklch`
  override when one makes sense. The tests enforce key parity.
- A new Tailwind binding belongs in `tailwindTheme.inline` when it references a
  runtime variable, and in `tailwindTheme.static` when it is a fixed scale.
- `var(--…)` references in the Tailwind map must resolve to a token; the tests
  enforce this too.
