import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "../lib/cn";

const recipe = cva(
  [
    "inline-flex shrink-0 items-center justify-center gap-sm rounded-none whitespace-nowrap",
    "border font-sans text-sm leading-none font-normal tracking-ui select-none",
    "transition-[color,background-color,border-color] duration-[160ms] ease-snap",
    "motion-reduce:transition-none",
    // The indicator sits inside the border, so pressing never nudges the line.
    "focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink",
    "disabled:pointer-events-none disabled:border-muted disabled:text-muted",
    "data-[disabled]:pointer-events-none data-[disabled]:border-muted data-[disabled]:text-muted",
  ],
  {
    variants: {
      variant: {
        // A disabled primary keeps the button's weight instead of a fill under
        // muted text: the same muted surface the composer's disabled publish
        // uses, so a grey label never sits on the accent fill.
        primary: "border-accent bg-accent text-on-accent hover:bg-accent-strong disabled:bg-soft",
        secondary: "border-ink bg-transparent text-ink hover:bg-ink/5 active:bg-ink/10",
        outline: "border-line bg-transparent text-ink hover:border-ink",
        ghost: "border-transparent bg-transparent text-ink-2 hover:bg-hover hover:text-ink",
        danger: "border-danger bg-transparent text-danger hover:bg-danger/10",
      },
      size: {
        sm: "h-7 px-sm text-xs",
        md: "h-8 px-md",
        lg: "h-9 px-lg",
        icon: "size-8 p-0",
      },
    },
    defaultVariants: {
      variant: "primary",
      size: "md",
    },
  },
);

export type ButtonVariantProps = VariantProps<typeof recipe>;

export interface ButtonVariantsOptions extends ButtonVariantProps {
  className?: string;
}

/**
 * The visual recipe, exported so links and other elements can look like a
 * button without duplicating classes. The final `cn()` also resolves a
 * consumer's `className` against the variant classes.
 */
export function buttonVariants({ className, ...variants }: ButtonVariantsOptions = {}): string {
  return cn(recipe(variants), className);
}
