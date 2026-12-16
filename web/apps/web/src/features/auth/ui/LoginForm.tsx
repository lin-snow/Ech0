import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@ech0/ui/button";
import { Link, useNavigate } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { errorMessageKey, isApiError } from "@/api/errors";
import { FormAlert } from "@/components/ui/FormAlert";
import { OrDivider } from "@/components/ui/OrDivider";
import { PasswordField } from "@/components/ui/PasswordField";
import { TextField } from "@/components/ui/TextField";
import { CaptchaGate, useCaptcha } from "@/features/captcha";
import { safeRedirect } from "@/lib/url";
import { useAuthMethods, useConditionalPasskey, useLogin, usePasskeyLogin } from "../api";
import { createLoginSchema, loginFailureOf, type LoginValues } from "../model";
import { passkeySupported } from "../passkey";
import { PasskeyButton } from "./PasskeyButton";
import { ProviderButtons } from "./ProviderButtons";

interface LoginFormProps {
  redirect?: string;
  notice?: string;
}

/** WebAuthn and API failures the user can act on; everything else stays generic. */
function passkeyFailureKey(error: unknown) {
  if (error instanceof DOMException) {
    if (error.name === "NotAllowedError") return "auth.passkey.cancelled" as const;
    if (error.name === "SecurityError") return "auth.passkey.origin" as const;
    if (error.name === "NotSupportedError") return "auth.passkey.unsupported" as const;
  }
  if (isApiError(error) && error.reason === "PRECONDITION_FAILED") {
    return "auth.passkey.config" as const;
  }
  return "auth.passkey.failed" as const;
}

export function LoginForm({ redirect, notice }: LoginFormProps) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const { data: methods } = useAuthMethods();
  const login = useLogin();
  const passkey = usePasskeyLogin();
  const [formError, setFormError] = useState("");

  const schema = useMemo(() => createLoginSchema(t), [t]);
  const form = useForm<LoginValues>({
    resolver: zodResolver(schema),
    defaultValues: { username: "", password: "" },
    mode: "onSubmit",
  });

  const onAuthenticated = useCallback(() => {
    void navigate({ href: safeRedirect(redirect) });
  }, [navigate, redirect]);

  // Validation and failure copy are snapshots; drop them when the locale moves.
  useEffect(() => {
    const clear = () => {
      setFormError("");
      form.clearErrors();
    };
    i18n.on("languageChanged", clear);
    return () => {
      i18n.off("languageChanged", clear);
    };
  }, [i18n, form]);

  const passkeyAvailable = Boolean(methods?.passkey) && passkeySupported();
  useConditionalPasskey(passkeyAvailable, onAuthenticated);

  const providers = methods?.providers ?? [];
  const passwordEnabled = methods?.password !== false;
  const alternatives = passkeyAvailable || providers.length > 0;
  const busy = login.isPending || passkey.isPending;
  const captchaRequired = Boolean(passwordEnabled && methods?.captcha?.protectLogin);
  const captcha = useCaptcha(captchaRequired, methods?.captcha?.endpoint, "manual");

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    if (captchaRequired && !captcha.token) {
      setFormError(t("auth.captcha.required"));
      return;
    }
    try {
      await login.mutateAsync({
        username: values.username.trim(),
        password: values.password,
        captchaToken: captchaRequired ? captcha.token : undefined,
      });
      onAuthenticated();
    } catch (error) {
      const failure = loginFailureOf(error);
      if (failure.kind === "invalid") {
        setFormError(t("auth.errors.invalidCredentials"));
      } else if (failure.kind === "disabled") {
        setFormError(t("auth.errors.accountDisabled"));
      } else if (failure.kind === "rateLimited") {
        setFormError(t("auth.errors.rateLimited", { seconds: failure.retryAfter }));
      } else {
        setFormError(t(errorMessageKey(error)));
      }
      // The server consumes the token before it checks credentials.
      if (captchaRequired) captcha.reset();
    }
  });

  const handlePasskey = async () => {
    setFormError("");
    try {
      await passkey.mutateAsync(form.getValues("username").trim());
      onAuthenticated();
    } catch (error) {
      setFormError(t(passkeyFailureKey(error)));
    }
  };

  return (
    <>
      {notice ? <FormAlert>{notice}</FormAlert> : null}

      <form noValidate onSubmit={onSubmit} aria-busy={busy} className="flex flex-col gap-xl">
        {formError ? <FormAlert>{formError}</FormAlert> : null}

        {passwordEnabled ? (
          <>
            <TextField
              id="login-username"
              label={t("auth.fields.username")}
              autoComplete="username webauthn"
              autoCapitalize="none"
              spellCheck={false}
              error={form.formState.errors.username?.message}
              {...form.register("username")}
            />
            <PasswordField
              id="login-password"
              label={t("auth.fields.password")}
              autoComplete="current-password"
              error={form.formState.errors.password?.message}
              {...form.register("password")}
            />
            <CaptchaGate captcha={captcha} />
            <Button
              type="submit"
              variant="secondary"
              className="w-full"
              disabled={busy || (captchaRequired && captcha.phase !== "solved")}
            >
              {login.isPending ? (
                <>
                  <Loader2
                    size={16}
                    className="animate-spin motion-reduce:animate-none"
                    aria-hidden="true"
                  />
                  {t("auth.login.submitting")}
                </>
              ) : (
                t("auth.login.submit")
              )}
            </Button>
          </>
        ) : null}

        {passwordEnabled && alternatives ? <OrDivider label={t("auth.divider.or")} /> : null}

        {passkeyAvailable || providers.length > 0 ? (
          <div className="flex flex-col gap-sm">
            {passkeyAvailable ? (
              <PasskeyButton pending={passkey.isPending} disabled={busy} onClick={handlePasskey} />
            ) : null}

            {providers.length > 0 ? (
              <div className="flex flex-col gap-xs">
                <ProviderButtons providers={providers} disabled={busy} />
                {methods?.oauthAutoProvision === false ? (
                  <p className="text-xs leading-relaxed text-muted">
                    {t("auth.login.providerLinkOnly")}
                  </p>
                ) : null}
              </div>
            ) : null}
          </div>
        ) : null}
      </form>

      {methods?.allowRegister ? (
        <p className="mt-xl">
          <Link
            to="/register"
            search={{ redirect }}
            className="text-ink-2 underline decoration-muted underline-offset-4 transition-colors hover:text-ink hover:decoration-ink"
          >
            {t("auth.login.register")}
          </Link>
        </p>
      ) : null}
    </>
  );
}
