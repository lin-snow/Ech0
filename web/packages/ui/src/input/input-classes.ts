import { cn } from "../lib/cn";

/**
 * The hairline field shared by every text input and `Field.Control`: one
 * square border, no fill, and the focus indicator drawn inside the border so
 * the box never grows. Matching rules rather than a new control keeps the
 * border color honest in both themes.
 */
export const inputClassName = cn(
  "block h-8 w-full rounded-none border border-ink bg-transparent px-sm py-0 text-sm text-ink tracking-ui",
  // A 16px field stops iOS from zooming the page when it takes focus.
  "any-pointer-coarse:text-base",
  "placeholder:text-muted",
  "transition-colors motion-reduce:transition-none",
  "focus:outline-2 focus:-outline-offset-1 focus:outline-ink",
  "aria-invalid:border-danger aria-invalid:focus:outline-danger",
  "data-[invalid]:border-danger data-[invalid]:focus:outline-danger",
  "disabled:cursor-not-allowed disabled:border-muted disabled:text-muted",
  "data-[disabled]:cursor-not-allowed data-[disabled]:border-muted data-[disabled]:text-muted",
);
