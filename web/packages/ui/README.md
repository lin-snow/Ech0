# @ech0/ui

The styled primitive layer for Ech0. It wraps [Base UI](https://base-ui.com)
for behaviour and exposes Ech0's token-bound Tailwind classes, variants, and
composition rules. It knows nothing about the router, the query cache, the API
client, or translations.

## Import from a subpath, never the package root

The package ships one entry per public component and no root barrel. This keeps
tree-shaking, type checking, and the public surface honest.

```tsx
import { Button } from "@ech0/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@ech0/ui/dialog";
import { Field, FieldDescription, FieldError, FieldLabel } from "@ech0/ui/field";
import { Input } from "@ech0/ui/input";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@ech0/ui/tooltip";
import { cn } from "@ech0/ui/cn";
```

Business code must not import `@base-ui/react/*`. Lint enforces that for the
app's feature, route, entity, shared, page, and component directories; the
toast provider is the one temporary exception until its host moves into this
package.

For links, use the recipe instead of a Base UI button. A Base UI `Button`
rendered as an anchor keeps button semantics on purpose.

```tsx
<Link className={buttonVariants({ variant: "secondary" })}>Back home</Link>
```

## Composition

Base UI parts stay composable. Wrappers add classes and ergonomic defaults; they
do not replace the primitive's state or its `render` prop.

```tsx
<Dialog>
  <DialogTrigger render={<Button variant="outline" />}>Open</DialogTrigger>
  <DialogContent>
    <DialogTitle>Settings</DialogTitle>
    <p className="text-sm text-muted">Change how this instance behaves.</p>
  </DialogContent>
</Dialog>
```

Every dialog content must include a `DialogTitle`; Base UI uses it as the
accessible name of the modal.

```tsx
<Field>
  <FieldLabel>Title</FieldLabel>
  <Input />
  <FieldDescription>Shown on your timeline.</FieldDescription>
  <FieldError match>Required.</FieldError>
</Field>
```

```tsx
<TooltipProvider>
  <Tooltip>
    <TooltipTrigger render={<Button variant="ghost" size="icon" aria-label="Copy" />}>
      <CopyIcon />
    </TooltipTrigger>
    <TooltipContent>Copy the share link</TooltipContent>
  </Tooltip>
</TooltipProvider>
```

Rules:

- Text arrives through props; this package never calls `t()`.
- Tooltips are visual-only by design. Their trigger must carry its own
  accessible name (`aria-label`), matching the tooltip text.
- Dialog and tooltip portals render into `document.body`. The app owns the
  provider host and any portal container override.
- Every interactive component is keyboard-operable and has a visible focus ring
  in all four themes.
- `className` is merged last through `cn()`, so consumers can override classes.
- Variants are data (`cva`), not string concatenation. Export the recipe when a
  non-button element must look like a button (`buttonVariants`).

## Styling contract

Components only use semantic utilities backed by the app's token variables:

`bg-surface`, `bg-soft`, `bg-accent`, `text-ink`, `text-ink-2`, `text-muted`,
`text-on-accent`, `border-line`, `bg-overlay`, `ring-focus`, `rounded-control`,
`rounded-panel`, `rounded-pill`, `shadow-card`, `shadow-popover`, and the named
spacing scale (`p-md`, `gap-sm`, …). No literal colours, no `dark:` variants,
no arbitrary values.

The UI package ships no global CSS. `apps/web/src/app/styles/app.css` imports
Tailwind, `@ech0/tokens/style.css`, and `@ech0/tokens/tailwind-theme.css`, then
registers this package's source with `@source` so utility extraction sees the
classes in `src/`.

## Adding a component

1. Create `src/<name>/<name>.tsx` plus `src/<name>/index.ts` and a colocated
   `*.test.tsx`.
2. Wrap the Base UI part(s). Keep compound anatomy together in one file until it
   genuinely outgrows it.
3. Use `cva()` for variants and `mergeClassName()` for `className`; never
   hard-code text.
4. Add the subpath to `package.json#exports`.
5. Export its props type from the component entry.
6. Cover open/close, disabled, keyboard, and accessible-name behaviour with
   Testing Library.

Do not put page sections (`EchoCard`, `NavBar`, settings forms) here. They live
in `apps/web`.

## Commands

```bash
vp run -F @ech0/ui build
vp run -F @ech0/ui test
vp run -F @ech0/ui type-check
```

`vp pack` emits one ESM entry per `src/*/index.ts`, with declarations and source
maps, into `dist/`.
