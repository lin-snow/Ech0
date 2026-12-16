import { cn } from "@ech0/ui/cn";
import type { ComponentProps, ReactNode } from "react";

interface ComposerActionProps extends Omit<ComponentProps<"button">, "children"> {
  /** The accessible name; the visible form is the icon alone. */
  label: string;
  /** Draws the icon in the active colour. */
  active?: boolean;
  /** A count for surfaces that keep something (attachments, tags). */
  badge?: number;
  /** Normally one lucide icon. */
  children?: ReactNode;
}

/** The square icon action shared by the composer's footer controls. */
export function ComposerAction({
  label,
  active,
  badge,
  className,
  children,
  ...props
}: ComposerActionProps) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      data-active={active ? "true" : undefined}
      className={cn(
        "inline-flex h-8 shrink-0 items-center justify-center gap-2xs px-sm text-muted transition-colors",
        "hover:bg-soft hover:text-ink",
        "focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink",
        "data-[active=true]:text-ink",
        "data-[popup-open=true]:bg-soft data-[popup-open=true]:text-ink",
        "[&_svg]:size-4",
        className,
      )}
      {...props}
    >
      {children}
      {badge ? <span className="text-micro font-semibold text-accent">{badge}</span> : null}
    </button>
  );
}
