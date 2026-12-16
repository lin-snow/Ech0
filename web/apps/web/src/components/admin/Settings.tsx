import { Badge } from "@ech0/ui/badge";
import { Button } from "@ech0/ui/button";
import { cn } from "@ech0/ui/cn";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

interface SettingsGroupProps {
  /** Optional: a tabbed page already names the group above the card. */
  title?: string;
  children: ReactNode;
  className?: string;
}

/** A settings group: an optional heading above one hairline card. */
export function SettingsGroup({ title, children, className }: SettingsGroupProps) {
  return (
    <section className={cn("flex flex-col gap-sm", className)}>
      {title ? <h2 className="px-lg text-sm font-semibold tracking-ui text-ink">{title}</h2> : null}
      <div className="overflow-hidden border border-line bg-surface">{children}</div>
    </section>
  );
}

/** Divides rows without a border on the last one. */
export function SettingsList({ children }: { children: ReactNode }) {
  return <div className="divide-y divide-line">{children}</div>;
}

interface SettingsRowProps {
  label: ReactNode;
  description?: ReactNode;
  /** Wire the label to its control; omit when the control names itself. */
  htmlFor?: string;
  /** `inline` puts the control to the right on wide screens; `stacked` always
   * stacks it below the label for wide editors such as code fields. */
  orientation?: "inline" | "stacked";
  /** `end` pushes an intrinsically sized control, such as a switch, to the
   * inline end of the control column; full-width controls are unaffected. */
  align?: "start" | "end";
  children: ReactNode;
}

export function SettingsRow({
  label,
  description,
  htmlFor,
  orientation = "inline",
  align = "start",
  children,
}: SettingsRowProps) {
  const stacked = orientation === "stacked";

  return (
    <div
      className={cn(
        "grid gap-sm px-lg py-md",
        stacked ? "grid-cols-1" : "sm:grid-cols-[minmax(0,1fr)_16rem] sm:items-start sm:gap-md",
      )}
    >
      <div className="min-w-0">
        {htmlFor ? (
          <label htmlFor={htmlFor} className="text-sm font-medium tracking-ui text-ink">
            {label}
          </label>
        ) : (
          <span className="text-sm font-medium tracking-ui text-ink">{label}</span>
        )}
        {description ? (
          <p className="mt-2xs text-xs leading-relaxed text-muted">{description}</p>
        ) : null}
      </div>
      <div
        className={cn(
          "min-w-0",
          align === "end" && "flex flex-col items-end",
          !stacked && "sm:pt-0.5",
        )}
      >
        {children}
      </div>
    </div>
  );
}

interface ApplyStatusProps {
  /** The wire carries a plain string; only pending and failed are rendered. */
  status?: string;
  applyError?: string;
  retrying?: boolean;
  onRetry: () => void;
}

/**
 * Only an unfinished apply earns space on the page: "applying" while the
 * runtime catches up and an error with a retry when it does not. Revisions are
 * an implementation detail, and a finished apply is silent.
 */
export function ApplyStatus({ status, applyError, retrying, onRetry }: ApplyStatusProps) {
  const { t } = useTranslation();

  if (status !== "pending" && status !== "failed") return null;

  return (
    <div className="flex flex-col gap-xs text-xs text-muted" role="status">
      <div className="flex flex-wrap items-center gap-sm">
        <Badge tone={status === "failed" ? "danger" : "accent"}>
          {t(`admin.settings.apply.${status}`)}
        </Badge>
        {status === "pending" ? <span>{t("admin.settings.apply.pendingHint")}</span> : null}
      </div>
      {status === "failed" ? (
        <div className="flex flex-wrap items-center gap-sm">
          <p className="text-danger">{applyError || t("admin.settings.apply.failedHint")}</p>
          <Button type="button" variant="outline" size="sm" disabled={retrying} onClick={onRetry}>
            {retrying ? t("common.retrying") : t("common.retry")}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
interface SettingsSaveBarProps {
  dirty: boolean;
  pending: boolean;
  onDiscard: () => void;
}

/** The staged-save footer; it exists only while there is something to save. */
export function SettingsSaveBar({ dirty, pending, onDiscard }: SettingsSaveBarProps) {
  const { t } = useTranslation();

  if (!dirty && !pending) return null;

  return (
    <div className="sticky bottom-0 z-20 order-last flex flex-wrap items-center justify-between gap-sm border border-line bg-surface px-lg py-sm">
      <p className="flex items-center gap-sm text-xs text-muted">
        <span aria-hidden="true" className="size-1.5 rounded-pill bg-ink" />
        {pending ? t("admin.settings.saving") : t("admin.settings.unsaved")}
      </p>
      <div className="flex items-center gap-sm">
        <Button type="button" variant="ghost" size="sm" disabled={pending} onClick={onDiscard}>
          {t("common.discard")}
        </Button>
        <Button type="submit" size="sm" disabled={!dirty || pending}>
          {pending ? t("common.saving") : t("common.saveChanges")}
        </Button>
      </div>
    </div>
  );
}
