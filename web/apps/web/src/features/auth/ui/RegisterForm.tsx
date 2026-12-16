import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@ech0/ui/button";
import { Link, useNavigate } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
import { FormAlert } from "@/components/ui/FormAlert";
import { PasswordField } from "@/components/ui/PasswordField";
import { TextField } from "@/components/ui/TextField";
import { CaptchaGate, useCaptcha } from "@/features/captcha";
import { safeRedirect } from "@/lib/url";
import { useAuthMethods, useRegister } from "../api";
import { createRegisterSchema, registerFailureOf, type RegisterValues } from "../model";

interface RegisterFormProps {
  redirect?: string;
}

export function RegisterForm({ redirect }: RegisterFormProps) {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const register = useRegister();
  const { data: methods } = useAuthMethods();
  const [formError, setFormError] = useState("");
  const captchaRequired = Boolean(methods?.captcha?.protectRegister);
  const captcha = useCaptcha(captchaRequired, methods?.captcha?.endpoint, "manual");

  const schema = useMemo(() => createRegisterSchema(t), [t]);
  const form = useForm<RegisterValues>({
    resolver: zodResolver(schema),
    defaultValues: { username: "", email: "", password: "" },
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

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    if (captchaRequired && !captcha.token) {
      setFormError(t("auth.captcha.required"));
      return;
    }
    try {
      await register.mutateAsync({
        username: values.username.trim(),
        email: values.email.trim().toLowerCase() || undefined,
        password: values.password,
        locale: i18n.language.startsWith("zh") ? "zh-CN" : "en-US",
        timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || undefined,
        captchaToken: captchaRequired ? captcha.token : undefined,
      });
      onAuthenticated();
    } catch (error) {
      const failure = registerFailureOf(error);
      if (failure.kind === "closed") {
        setFormError(t("auth.register.closedInline"));
      } else if (failure.kind === "quota") {
        setFormError(t("auth.register.quota"));
      } else if (failure.kind === "conflict") {
        setFormError(t("auth.register.conflict"));
      } else if (failure.kind === "rateLimited") {
        setFormError(t("auth.errors.rateLimited", { seconds: failure.retryAfter }));
      } else {
        setFormError(t(errorMessageKey(error)));
      }
      // The server consumes the token before it creates the account.
      if (captchaRequired) captcha.reset();
    }
  });

  return (
    <>
      <form
        noValidate
        onSubmit={onSubmit}
        aria-busy={register.isPending}
        className="flex flex-col gap-xl"
      >
        {formError ? <FormAlert>{formError}</FormAlert> : null}
        <TextField
          id="register-username"
          label={t("auth.fields.username")}
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          error={form.formState.errors.username?.message}
          {...form.register("username")}
        />
        <TextField
          id="register-email"
          label={t("auth.fields.email")}
          type="email"
          inputMode="email"
          autoComplete="email"
          spellCheck={false}
          error={form.formState.errors.email?.message}
          {...form.register("email")}
        />
        <PasswordField
          id="register-password"
          label={t("auth.fields.password")}
          autoComplete="new-password"
          error={form.formState.errors.password?.message}
          {...form.register("password")}
        />
        <CaptchaGate captcha={captcha} />
        <Button
          type="submit"
          variant="secondary"
          className="w-full"
          disabled={register.isPending || (captchaRequired && captcha.phase !== "solved")}
        >
          {register.isPending ? (
            <>
              <Loader2
                size={16}
                className="animate-spin motion-reduce:animate-none"
                aria-hidden="true"
              />
              {t("auth.register.submitting")}
            </>
          ) : (
            t("auth.register.submit")
          )}
        </Button>
      </form>

      <p className="mt-xl">
        <Link
          to="/login"
          search={{ redirect }}
          className="text-ink-2 underline decoration-muted underline-offset-4 transition-colors hover:text-ink hover:decoration-ink"
        >
          {t("auth.register.signIn")}
        </Link>
      </p>
    </>
  );
}
