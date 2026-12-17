import { cn } from "@ech0/ui/cn";
import { Check, Loader2, RotateCcw } from "lucide-react";
import { useTranslation } from "react-i18next";
import type { CaptchaControl } from "./useCaptcha";

/**
 * The proof-of-work row. It mirrors a form field: same height, square border
 * and muted copy, so it reads as another input rather than a widget dropped in
 * from elsewhere.
 */
export function CaptchaGate({ captcha }: { captcha: CaptchaControl }) {
  const { t } = useTranslation();

  if (captcha.phase === "idle") {
    if (!captcha.enabled || captcha.mode !== "manual") return null;
    return (
      <button
        type="button"
        onClick={captcha.start}
        className="flex h-8 w-full items-center gap-sm border border-ink px-sm text-sm text-muted transition-colors hover:bg-ink/5 hover:text-ink focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink active:bg-ink/10"
      >
        <span aria-hidden="true" className="size-3 shrink-0 border border-ink" />
        {t("auth.captcha.start")}
      </button>
    );
  }

  const failed = captcha.phase === "failed";
  const label = failed
    ? t("auth.captcha.failed")
    : captcha.phase === "solved"
      ? t("auth.captcha.solved")
      : t("auth.captcha.working");

  return (
    <div className="relative flex h-8 w-full items-center justify-between gap-md overflow-hidden border border-ink px-sm text-sm">
      <span className="flex min-w-0 items-center gap-sm">
        {captcha.phase === "working" ? (
          <Loader2
            size={14}
            className="shrink-0 animate-spin text-muted motion-reduce:animate-none"
            aria-hidden="true"
          />
        ) : null}
        {captcha.phase === "solved" ? (
          <Check size={14} className="shrink-0" aria-hidden="true" />
        ) : null}
        <span
          role={failed ? "alert" : "status"}
          aria-live="polite"
          className={cn("truncate", captcha.phase === "working" && "text-muted")}
        >
          {label}
        </span>
      </span>

      {failed ? (
        <button
          type="button"
          onClick={captcha.reset}
          className="flex shrink-0 items-center gap-xs text-xs text-ink-2 underline decoration-muted underline-offset-4 transition-colors hover:text-ink hover:decoration-ink focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink"
        >
          <RotateCcw size={12} aria-hidden="true" />
          {t("auth.captcha.retry")}
        </button>
      ) : (
        <span aria-hidden="true" className="shrink-0 text-xs tabular-nums text-muted">
          {captcha.phase === "working" ? `${Math.round(captcha.progress * 100)}%` : null}
        </span>
      )}

      {captcha.phase === "working" ? (
        <span aria-hidden="true" className="absolute inset-x-0 bottom-0 h-px bg-line">
          <span
            className="block h-full origin-left bg-ink transition-transform duration-300 ease-out motion-reduce:transition-none"
            style={{ transform: `scaleX(${captcha.progress})` }}
          />
        </span>
      ) : null}
    </div>
  );
}
