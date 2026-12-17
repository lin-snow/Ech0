import { ArrowUpRight } from "lucide-react";
import type { ReactNode } from "react";
import { cn } from "@ech0/ui/cn";

/** The square hairline frame every extension card sits in. */
export const extensionFrameClass =
  "flex w-full max-w-[28rem] min-w-0 border border-line bg-surface transition-colors";

/** Inner layout of a compact row: leading tile, one text column, optional control. */
export const extensionRowClass = "flex min-w-0 items-center gap-md px-md py-sm text-left";

/** Interactive surface for a row that acts in place. */
export const extensionRowInteractiveClass =
  "transition-colors hover:bg-soft/40 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ink";

/**
 * The frame for extension cards with their own internal layout (embedded
 * players, expansion states). Compact reference cards use ExtensionLinkCard.
 */
export function ExtensionShell({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={cn(extensionFrameClass, "flex-col overflow-hidden", className)}>{children}</div>
  );
}

/** The 2.5rem square tile that anchors an extension's source. */
export function ExtensionTile({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        "flex size-10 shrink-0 items-center justify-center overflow-hidden bg-soft text-muted [&_svg]:size-4",
        className,
      )}
    >
      {children}
    </span>
  );
}

interface ExtensionRowProps {
  icon: ReactNode;
  title: ReactNode;
  meta?: ReactNode;
  /** Render the secondary line in mono for hosts, ids, and coordinates. */
  mono?: boolean;
  /** A trailing visual or control inside the row's own hit area. */
  trailing?: ReactNode;
}

/** One-line title over an optional muted meta line, with a leading tile. */
export function ExtensionRow({ icon, title, meta, mono, trailing }: ExtensionRowProps) {
  return (
    <>
      <ExtensionTile>{icon}</ExtensionTile>
      <span className="flex min-w-0 flex-1 flex-col gap-2xs">
        <span className="truncate text-compact leading-snug font-medium text-ink" dir="auto">
          {title}
        </span>
        {meta ? (
          <span className={cn("truncate text-meta text-muted", mono && "font-mono")} dir="ltr">
            {meta}
          </span>
        ) : null}
      </span>
      {trailing ? <span className="inline-flex shrink-0 items-center">{trailing}</span> : null}
    </>
  );
}

interface ExtensionLinkCardProps {
  /** External destination; without one the row is static copy. */
  href?: string | null;
  ariaLabel?: string;
  className?: string;
  children: ReactNode;
}

/**
 * A compact reference card. The whole frame is one external link when `href`
 * is set; there is no toolbar strip, so the row carries the identity itself.
 */
export function ExtensionLinkCard({
  href,
  ariaLabel,
  className,
  children,
}: ExtensionLinkCardProps) {
  if (!href) {
    return (
      <div className={cn(extensionFrameClass, "items-center gap-md px-md py-sm", className)}>
        {children}
      </div>
    );
  }

  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer noopener"
      aria-label={ariaLabel}
      className={cn(
        extensionFrameClass,
        "group items-center gap-md px-md py-sm hover:border-line-strong hover:bg-soft/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink",
        className,
      )}
    >
      {children}
      <ArrowUpRight
        aria-hidden="true"
        className="ms-auto size-4 shrink-0 text-muted transition-colors group-hover:text-ink"
      />
    </a>
  );
}

/** Quiet external jump control beside rows that act in place. */
export function ExtensionOpenLink({
  href,
  label,
  className,
}: {
  href: string;
  label: string;
  className?: string;
}) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer noopener"
      aria-label={label}
      title={label}
      className={cn(
        "inline-flex size-8 shrink-0 items-center justify-center text-muted transition-colors hover:bg-hover hover:text-ink focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ink",
        className,
      )}
    >
      <ArrowUpRight aria-hidden="true" className="size-3.5" />
    </a>
  );
}
