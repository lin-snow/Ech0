import type { ErrorComponentProps } from "@tanstack/react-router";
import { Button } from "@ech0/ui/button";
import { useTranslation } from "react-i18next";
import { errorMessageKey, errorRequestId, fieldErrorsOf } from "@/api/errors";

/** One error surface for route loaders, guards, and render failures. */
export function RouteError({ error, reset }: ErrorComponentProps) {
  const { t } = useTranslation();
  const violations = fieldErrorsOf(error);
  const requestId = errorRequestId(error);

  return (
    <div className="flex min-h-dvh flex-col items-center justify-center gap-3 px-6 text-center">
      <h1 className="font-display text-3xl font-bold tracking-tight">{t("error.title")}</h1>
      <p className="max-w-[24rem] text-sm text-muted">{t(errorMessageKey(error))}</p>

      {violations.length > 0 ? (
        <ul className="max-w-[24rem] space-y-1 text-left text-xs text-muted" role="alert">
          {violations.map(({ field, message }) => (
            <li key={field}>
              <span className="font-medium text-ink">{field}</span>: {message}
            </li>
          ))}
        </ul>
      ) : null}

      <Button className="mt-2" variant="secondary" onClick={reset}>
        {t("error.retry")}
      </Button>

      {requestId ? (
        <p className="text-[11px] text-muted">
          {t("error.requestId")}: {requestId}
        </p>
      ) : null}
    </div>
  );
}
