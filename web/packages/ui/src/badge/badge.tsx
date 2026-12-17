import { cva, type VariantProps } from "class-variance-authority";
import type { ComponentProps } from "react";
import { cn } from "../lib/cn";

const recipe = cva(
  "inline-flex items-center gap-2xs rounded-none border px-xs py-2xs text-xs font-medium leading-none tracking-ui",
  {
    variants: {
      tone: {
        neutral: "border-line text-muted",
        accent: "border-ink text-ink",
        success: "border-success/40 text-success",
        danger: "border-danger/40 text-danger",
      },
    },
    defaultVariants: {
      tone: "neutral",
    },
  },
);

export interface BadgeProps extends ComponentProps<"span">, VariantProps<typeof recipe> {}

/** A compact status label. The tone is semantic, never a brand colour. */
export function Badge({ className, tone, ...props }: BadgeProps) {
  return <span className={cn(recipe({ tone }), className)} {...props} />;
}
