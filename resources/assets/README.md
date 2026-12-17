# Ech0 mark assets — the echo bird

The original Echo Bird, extracted unchanged from the character sheet: a zero
with a beak. The ring is the body and the zero; the orange wedge is the voice;
the eye is the only moving part. This is the bird as it was drawn — the beak
keeps its original overhang. The shorter beaks from the later study were not
adopted.

The archived nest mark lives in `resources/assets/archive/`. This folder is the
bird.

## Files

| file | use |
| --- | --- |
| `ech0-bird.svg` | Primary mark. Rough ink, orange beak, 64 viewBox. |
| `ech0-bird-plain.svg` | Same geometry without the rough filter. Use only where SVG filters are unavailable. |
| `ech0-bird-small.svg` | Redrawn small mark for 16–32 px: thicker ring, larger eye, no crest or wing lines. |
| `ech0-bird-sleep.svg` | Closed eye, for empty states and night mode. |
| `ech0-bird-mono.svg` | One ink: the beak drops the orange for stamps and one-color print. |
| `ech0-icon-paper.svg` | 512 app icon, paper ground. |
| `ech0-icon-ink.svg` | 512 app icon, ink ground. |
| `ech0-icon-sage.svg` | 512 app icon, sage ground. |
| `ech0-icon-product.svg` | 512 app icon, product orange ground, cream mark. |
| `ech0-icon-sheet.svg` | Four-up contact sheet for docs. |

## Colors

| token | value |
| --- | --- |
| Ink | `#1A1814` |
| Paper | `#F7F1E5` |
| Cream | `#FFF4E4` |
| Sage | `#DEE4D3` |
| Product orange | `#D94E09` |

The ink-ground mark uses Paper `#EFE6D5`. The product-ground mark is Cream
`#FFF4E4`, beak included, because orange on orange would disappear.

## Rules

- The ring is the `0`. Do not replace the `0` in “Ech0” with the bird.
- Orange belongs to the beak only. It is the first thing to drop in one-color
  work; the mark still reads as a bird without it.
- The beak overlaps the ring at the top left. That overlap is the drawing, not
  a rendering error. Do not pull it off the head.
- The small mark is redrawn, not scaled. Do not shrink `ech0-bird.svg` below
  32 px.
- The rough edge is part of the drawing. Keep the SVG filter in browser use;
  use `ech0-bird-plain.svg` only when a renderer cannot handle it.

## Use

```html
<img src="ech0-bird.svg" width="32" height="32" alt="">
```
