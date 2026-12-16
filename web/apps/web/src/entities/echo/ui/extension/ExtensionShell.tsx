import { ArrowUpRight } from "lucide-react";
import type { ReactNode } from "react";
import { cn } from "@ech0/ui/cn";

interface ExtensionShellProps {
  icon: ReactNode;
  label: string;
  /** The whole card is one external link when it has no inner controls. */
  href?: string | null;
  /** An external jump control in the header for cards with inner controls. */
  action?: ReactNode;
  children: ReactNode;
  bodyClassName?: string;
  className?: string;
  ariaLabel?: string;
}

export function ExtensionShell({
  icon,
  label,
  href,
  action,
  children,
  bodyClassName,
  className,
  ariaLabel,
}: ExtensionShellProps) {
  const header = (
    <div className="flex min-h-9 items-center gap-xs border-b border-line px-md py-2xs">
      <span
        className="inline-flex size-3.5 shrink-0 items-center justify-center text-muted [&_svg]:size-3.5"
        aria-hidden="true"
      >
        {icon}
      </span>
      <span className="min-w-0 truncate text-micro font-semibold uppercase tracking-meta text-muted">
        {label}
      </span>
      {action ? (
        <span className="ms-auto inline-flex shrink-0 items-center">{action}</span>
      ) : href ? (
        <ArrowUpRight
          aria-hidden="true"
          className="ms-auto size-3.5 shrink-0 text-muted transition-colors group-hover:text-ink"
        />
      ) : null}
    </div>
  );
  const body = <div className={cn("min-w-0", bodyClassName ?? "p-md")}>{children}</div>;
  const surface = cn(
    "flex w-full max-w-[28rem] min-w-0 flex-col overflow-hidden rounded-media border border-line bg-surface transition-colors",
    className,
  );

  if (href) {
    return (
      <a
        href={href}
        target="_blank"
        rel="noreferrer noopener"
        aria-label={ariaLabel}
        className={cn(
          "group hover:border-line-strong hover:bg-soft/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink",
          surface,
        )}
      >
        {header}
        {body}
      </a>
    );
  }

  return (
    <article className={surface}>
      {header}
      {body}
    </article>
  );
}

/** The small external jump control used in an extension card header. */
export function ExtensionHeaderLink({ href, label }: { href: string; label: string }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer noopener"
      aria-label={label}
      title={label}
      className="inline-flex size-8 items-center justify-center rounded-control text-muted transition-colors hover:bg-hover hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
    >
      <ArrowUpRight aria-hidden="true" className="size-3.5" />
    </a>
  );
}
