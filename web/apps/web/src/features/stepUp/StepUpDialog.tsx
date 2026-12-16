import { Button } from "@ech0/ui/button";
import {
  Dialog,
  DialogBackdrop,
  DialogDescription,
  DialogPopup,
  DialogPortal,
  DialogTitle,
} from "@ech0/ui/dialog";
import { useQuery } from "@tanstack/react-query";
import { Loader2, X } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { isApiError, isSessionStale } from "@/api/errors";
import { FormAlert } from "@/components/ui/FormAlert";
import { OrDivider } from "@/components/ui/OrDivider";
import { PasswordField } from "@/components/ui/PasswordField";
import { authMethodsQuery, providerStartURL } from "@/features/auth/api";
import { PasskeyButton } from "@/features/auth/ui/PasskeyButton";
import { ProviderButtons } from "@/features/auth/ui/ProviderButtons";
import { stepUpOAuthWindowName, StepUpLoopError, useStepUp } from "./context";

type Busy = "password" | "passkey" | null;

/** The single re-authentication surface. It never navigates on success. */
export function StepUpDialog() {
  const { state, close } = useStepUp();
  return (
    <Dialog
      open={state.open}
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      {/*
        Step-up can open over an existing dialog. Its backdrop must cover that
        dialog too, so both layers sit above the default z-50 popup.
      */}
      <DialogPortal>
        <DialogBackdrop className="z-[60]" />
        <DialogPopup className="z-[70] w-[calc(100%-2rem)] max-w-[20rem] gap-0 rounded-none border-line-strong bg-page p-xl shadow-none">
          {state.open ? <StepUpForm onClose={close} /> : null}
        </DialogPopup>
      </DialogPortal>
    </Dialog>
  );
}

/** Mounted only while open so a cancelled attempt never leaks into the next one. */
function StepUpForm({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  const { state, confirmPassword, confirmPasskey } = useStepUp();
  const methods = useQuery(authMethodsQuery);
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<Busy>(null);

  const account = methods.data?.account;
  const passwordAvailable = account?.password ?? true;
  const passkeyAvailable = account?.passkey ?? false;
  const providers = methods.data?.providers ?? [];
  const alternatives = passkeyAvailable || providers.length > 0;
  const title = state.request.title ?? t("stepUp.title");
  const description = state.request.description ?? t("stepUp.description");

  function failure(error: unknown): string {
    if (error instanceof StepUpLoopError) return t("stepUp.errors.loop");
    if (!isApiError(error)) return t("stepUp.errors.failed");
    if (isSessionStale(error)) return t("stepUp.errors.loop");
    if (error.status === 401) return t("stepUp.errors.wrongPassword");
    if (error.status === 429 || error.code === 8) {
      return t("stepUp.errors.rateLimited", { seconds: error.retryAfter ?? 30 });
    }
    return t("stepUp.errors.failed");
  }

  async function submitPassword() {
    if (!password) {
      setError(t("stepUp.errors.passwordRequired"));
      return;
    }
    setBusy("password");
    setError(null);
    try {
      await confirmPassword(password);
    } catch (nextError) {
      setError(failure(nextError));
    } finally {
      setBusy(null);
    }
  }

  function startOAuth(providerId: string) {
    const returnTo = `${window.location.pathname}${window.location.search}${window.location.hash}`;
    const popup = window.open(
      providerStartURL(providerId, { stepUp: true, returnTo: "/stepup/oauth" }),
      stepUpOAuthWindowName,
      "popup,width=520,height=680",
    );
    // A blocked popup falls back to the redirect; only page state is lost.
    if (!popup) {
      window.location.assign(providerStartURL(providerId, { stepUp: true, returnTo }));
    }
  }

  async function runPasskey() {
    setBusy("passkey");
    setError(null);
    try {
      await confirmPasskey();
    } catch (nextError) {
      if (nextError instanceof DOMException && nextError.name === "NotAllowedError") {
        setError(t("stepUp.errors.passkeyCancelled"));
      } else {
        setError(failure(nextError));
      }
    } finally {
      setBusy(null);
    }
  }

  return (
    <>
      <div className="flex items-start gap-md">
        <div className="flex min-w-0 flex-1 flex-col gap-xs">
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="-me-sm -mt-sm size-9 shrink-0 rounded-none px-0"
          aria-label={t("common.close")}
          onClick={onClose}
        >
          <X size={16} aria-hidden="true" />
        </Button>
      </div>

      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          void submitPassword();
        }}
        aria-busy={busy !== null}
        className="mt-xl flex flex-col gap-xl"
      >
        {error ? <FormAlert>{error}</FormAlert> : null}

        {passwordAvailable ? (
          <>
            <PasswordField
              id="step-up-password"
              label={t("stepUp.passwordLabel")}
              autoComplete="current-password"
              autoFocus={!alternatives}
              value={password}
              onChange={(event) => setPassword(event.target.value)}
            />
            <Button type="submit" variant="secondary" className="w-full" disabled={busy !== null}>
              {busy === "password" ? (
                <>
                  <Loader2
                    size={16}
                    className="animate-spin motion-reduce:animate-none"
                    aria-hidden="true"
                  />
                  {t("stepUp.passwordSubmitting")}
                </>
              ) : (
                t("stepUp.passwordSubmit")
              )}
            </Button>
          </>
        ) : null}

        {passwordAvailable && alternatives ? <OrDivider label={t("stepUp.or")} /> : null}

        {alternatives ? (
          <div className="flex flex-col gap-sm">
            {passkeyAvailable ? (
              <PasskeyButton
                pending={busy === "passkey"}
                disabled={busy !== null}
                onClick={() => void runPasskey()}
              />
            ) : null}
            <ProviderButtons providers={providers} disabled={busy !== null} onStart={startOAuth} />
          </div>
        ) : null}
      </form>
    </>
  );
}
