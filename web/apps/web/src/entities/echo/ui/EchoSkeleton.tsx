import { cn } from "@ech0/ui/cn";

/**
 * The shape of a timeline row before its Echo arrives: the author's avatar
 * slot, the name line, and a body. The geometry matches `EchoFeedRow`, so
 * resolving the query does not move the rows below it.
 */
export function EchoSkeleton({ className }: { className?: string }) {
  return (
    <div
      aria-hidden="true"
      className={cn(
        "relative flex items-start gap-md px-lg pt-3.5 pb-md",
        "before:pointer-events-none before:absolute before:inset-x-[0.5px] before:bottom-0 before:h-px",
        "before:shadow-[inset_0_-0.5px_0_0_var(--border-divider)] before:content-['']",
        className,
      )}
    >
      <div className="flex w-avatar-column shrink-0 justify-center">
        <div className="size-avatar rounded-pill bg-soft" />
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-2xs pe-2.5">
        <div className="flex h-[27px] items-center">
          <div className="h-3 w-28 bg-soft" />
        </div>
        <div className="flex flex-col gap-xs">
          <div className="h-3 w-full bg-soft" />
          <div className="h-3 w-11/12 bg-soft" />
          <div className="h-3 w-2/3 bg-soft" />
        </div>
      </div>
    </div>
  );
}

/** The shape of one minimal row: a title line and a meta line. */
export function EchoMinimalSkeleton({ className }: { className?: string }) {
  return (
    <div aria-hidden="true" className={cn("flex flex-col gap-2xs border-b border-line py-sm", className)}>
      <div className="h-3 w-full bg-soft" />
      <div className="h-2.5 w-24 bg-soft" />
    </div>
  );
}
