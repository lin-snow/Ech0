import { Button, buttonVariants } from "@ech0/ui/button";
import { useMutation } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { CheckCircle2, Loader2 } from "lucide-react";
import { useState, type ChangeEvent } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { isApiError } from "@/api/errors";
import { useSession } from "@/api/session";
import { useLogout } from "../use-logout";
import { FormAlert } from "@/components/ui/FormAlert";
import { TextField } from "@/components/ui/TextField";
import { accountLabel } from "@/lib/auth";
import { DEVICE_CODE_LENGTH, formatDeviceCode, rawDeviceCode } from "../device";

type DeviceFailure = "invalid" | "expired" | "rateLimited" | "generic";

function deviceFailureOf(error: unknown): DeviceFailure {
  if (!isApiError(error)) return "generic";
  if (error.status === 404) return "invalid";
  if (error.status === 412) return "expired";
  if (error.status === 429) return "rateLimited";
  return "generic";
}

interface DeviceApprovalProps {
  initialCode?: string;
}

export function DeviceApproval({ initialCode }: DeviceApprovalProps) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { data: session } = useSession();
  const [code, setCode] = useState(() => formatDeviceCode(initialCode ?? ""));
  const [failure, setFailure] = useState<DeviceFailure | null>(null);
  const [retryAfter, setRetryAfter] = useState(60);
  const [approved, setApproved] = useState(false);

  // The text is derived at render so a language switch retranslates it.
  const error =
    failure === "invalid"
      ? t("auth.device.invalid")
      : failure === "expired"
        ? t("auth.device.expired")
        : failure === "rateLimited"
          ? t("auth.errors.rateLimited", { seconds: retryAfter })
          : failure === "generic"
            ? t("auth.device.failed")
            : "";

  const returnTo = rawDeviceCode(code)
    ? `/device?code=${encodeURIComponent(formatDeviceCode(code))}`
    : "/device";
  const logout = useLogout(returnTo);

  const approve = useMutation({
    mutationFn: (userCode: string) => api.auth.approveDevice(userCode),
  });

  const handleChange = (event: ChangeEvent<HTMLInputElement>) => {
    const next = formatDeviceCode(event.target.value);
    setCode(next);
    setFailure(null);
    void navigate({
      to: "/device",
      search: { code: next || undefined },
      replace: true,
    });
  };

  const handleApprove = async () => {
    setFailure(null);
    try {
      await approve.mutateAsync(rawDeviceCode(code));
      setApproved(true);
    } catch (error) {
      const kind = deviceFailureOf(error);
      if (kind === "rateLimited" && isApiError(error)) {
        setRetryAfter(Math.max(1, error.retryAfter ?? 60));
      }
      setFailure(kind);
    }
  };

  return (
    <div className="flex flex-col">
      {!approved ? (
        <div className="mb-lg flex items-center justify-between gap-md text-xs text-muted">
          <p className="min-w-0 truncate text-xs text-muted">
            {t("auth.device.signedInAs")}{" "}
            <span className="font-medium text-ink">@{accountLabel(session) || "—"}</span>
          </p>
          <button
            type="button"
            onClick={() => logout.mutate()}
            disabled={logout.isPending}
            className="shrink-0 text-xs font-medium text-ink-2 transition-colors hover:text-ink disabled:opacity-50"
          >
            {t("auth.device.switchAccount")}
          </button>
        </div>
      ) : null}

      {approved ? (
        <div role="status" className="flex flex-col items-center gap-sm text-center">
          <CheckCircle2 size={32} className="text-accent" aria-hidden="true" />
          <p className="text-sm font-medium text-ink">{t("auth.device.approved")}</p>
          <p className="text-xs leading-relaxed text-muted">{t("auth.device.approvedHint")}</p>
          <Link
            to="/"
            className={buttonVariants({
              variant: "secondary",
              size: "md",
              className: "mt-sm",
            })}
          >
            {t("auth.device.backHome")}
          </Link>
        </div>
      ) : (
        <form
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            void handleApprove();
          }}
          aria-busy={approve.isPending}
          className="flex flex-col gap-md"
        >
          {error ? <FormAlert>{error}</FormAlert> : null}
          <TextField
            id="device-code"
            label={t("auth.device.codeLabel")}
            description={t("auth.device.codeHint")}
            value={code}
            onChange={handleChange}
            inputMode="text"
            autoComplete="one-time-code"
            autoCapitalize="characters"
            spellCheck={false}
            maxLength={9}
            className="h-10 text-center font-mono text-base tracking-[0.25em] uppercase"
          />
          <Button
            type="submit"
            className="w-full"
            disabled={rawDeviceCode(code).length !== DEVICE_CODE_LENGTH || approve.isPending}
          >
            {approve.isPending ? (
              <>
                <Loader2
                  size={16}
                  className="animate-spin motion-reduce:animate-none"
                  aria-hidden="true"
                />
                {t("auth.device.approving")}
              </>
            ) : (
              t("auth.device.approve")
            )}
          </Button>
        </form>
      )}
    </div>
  );
}
