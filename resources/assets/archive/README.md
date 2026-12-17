> **Archived.** The current mark is the echo bird in `resources/assets/`. This
> folder keeps the nest exploration and its icon set for reference only.

# Ech0 mark assets — the nest

The mark is a drawn nest with one egg. It is ink on paper: no letter, no zero,
no brand color inside the drawing. The egg is negative space, so the mark takes
the color of whatever ground it sits on.

## Files

| file | use |
| --- | --- |
| `ech0-nest.svg` | Primary mark. Rough ink, transparent egg. `currentColor`, 96 viewBox. |
| `ech0-nest-plain.svg` | Same geometry without the rough filter. Use only where SVG filters are unavailable or for a manual small-size redraw. |
| `ech0-icon-paper.svg` | 512 app icon, paper ground. |
| `ech0-icon-ink.svg` | 512 app icon, ink ground. |
| `ech0-icon-sage.svg` | 512 app icon, sage ground. |
| `ech0-icon-product.svg` | 512 app icon, product orange ground. |
| `ech0-icon-sheet.svg` | Four-up contact sheet for docs. |

## Colors

| token | value |
| --- | --- |
| Ink | `#1A1814` |
| Paper | `#F7F1E5` |
| Cream | `#FFF4E4` |
| Sage | `#DEE4D3` |
| Product orange | `#D94E09` |

The ink-ground mark uses Paper `#EFE6D5`; the paper-ground icon uses `#F7F1E5`.
The product-ground mark uses Cream `#FFF4E4`.

## Rules

- The mark is a place, not a letter. Do not replace the `0` in “Ech0” with the nest.
- The egg is negative space. Do not fill it with a second color.
- The rough edge is part of the drawing. Keep the SVG filter in browser use;
  use `ech0-nest-plain.svg` only when a renderer cannot handle it.
- The icon reads at 16. The egg is the last detail to go; the tangle becomes a mark.

## Use

```html
<img src="ech0-nest.svg" width="32" height="32" alt="">
```
