import type { ReactNode } from "react";

interface PageHeaderProps {
  title: string;
  description?: string;
  actions?: ReactNode;
}

/** The page title and its supporting line; the shell owns the column around it. */
export function PageHeader({ title, description, actions }: PageHeaderProps) {
  return (
    <header className="flex flex-wrap items-start justify-between gap-md pb-md">
      <div className="min-w-0">
        <h1 className="text-2xl font-semibold leading-tight tracking-title text-ink wrap-anywhere">
          {title}
        </h1>
        {description ? (
          <p className="mt-xs max-w-prose text-xs leading-relaxed text-muted">{description}</p>
        ) : null}
      </div>
      {actions ? <div className="flex shrink-0 items-center gap-sm">{actions}</div> : null}
    </header>
  );
}

/** One card in the quiet admin column; a header only when there is something to say. */
export function Section({
  title,
  description,
  actions,
  children,
}: {
  title?: string;
  description?: string;
  actions?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="border border-line bg-surface">
      {title || description || actions ? (
        <header className="flex flex-wrap items-start justify-between gap-sm border-b border-line px-lg py-md">
          <div className="min-w-0">
            {title ? <h2 className="text-sm font-semibold tracking-ui text-ink">{title}</h2> : null}
            {description ? (
              <p className="mt-2xs text-xs leading-relaxed text-muted">{description}</p>
            ) : null}
          </div>
          {actions ? <div className="flex shrink-0 items-center gap-sm">{actions}</div> : null}
        </header>
      ) : null}
      {children}
    </section>
  );
}

export function EmptyState({ label, action }: { label: string; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-sm py-10 text-center">
      <p className="text-[13px] text-muted">{label}</p>
      {action ? <div className="flex items-center gap-sm">{action}</div> : null}
    </div>
  );
}

/** Feed rows at rest: an avatar column and three lines beside it. */
export function PostSkeleton() {
  return (
    <div className="flex items-start gap-sm border-b border-line py-lg" aria-hidden="true">
      <span className="size-avatar shrink-0 rounded-pill bg-soft" />
      <div className="flex min-w-0 flex-1 flex-col gap-xs">
        <span className="h-3 w-20 rounded-pill bg-soft" />
        <span className="h-3 w-full rounded-pill bg-soft" />
        <span className="h-3 w-11/12 rounded-pill bg-soft" />
        <span className="h-3 w-2/3 rounded-pill bg-soft" />
      </div>
    </div>
  );
}
