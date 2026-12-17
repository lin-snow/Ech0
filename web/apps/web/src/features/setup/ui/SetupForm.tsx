import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@ech0/ui/button";
import { Field, FieldLabel } from "@ech0/ui/field";
import { Select } from "@ech0/ui/select";
import { Switch } from "@ech0/ui/switch";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { ArrowLeft, Loader2 } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { Controller, useForm, type FieldPath } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { errorMessageKey, fieldErrorsOf } from "@/api/errors";
import { instanceKeys, publicSettingsKeys } from "@/api/keys";
import { FormAlert } from "@/components/ui/FormAlert";
import { PasswordField } from "@/components/ui/PasswordField";
import { TextField } from "@/components/ui/TextField";
import { LOCALE_ENDONYMS, SUPPORTED_LOCALES } from "@/lib/i18n/locales";
import { toast } from "@/lib/toast";
import { useSetupInstance } from "../api";
import { createSetupSchema, setupDefaults, setupFailureOf, type SetupFormValues } from "../model";

interface SetupStep {
  title: "auth.setup.account" | "auth.setup.site";
  fields: FieldPath<SetupFormValues>[];
}

/** Two short steps beat one long form: credentials first, then the site. */
const ACCOUNT_STEP: SetupStep = {
  title: "auth.setup.account",
  fields: ["username", "password", "confirmPassword", "email"],
};

const SITE_STEP: SetupStep = {
  title: "auth.setup.site",
  fields: ["siteTitle", "serverUrl", "locale", "allowRegister"],
};

const STEPS = [ACCOUNT_STEP, SITE_STEP] as const;

/**
 * The credential screens' field treatment: square, hairline, the rule itself
 * is the only line. Setup inherits it so first run and sign-in read as one app.
 */
const fieldClassName =
  "h-10 rounded-none border-ink-2 bg-transparent focus-visible:border-ink focus-visible:ring-0 aria-invalid:ring-0";

const selectClassName =
  "h-10 rounded-none border-ink-2 bg-transparent focus-visible:border-ink focus-visible:ring-0 data-[popup-open]:border-ink";

const submitClassName =
  "w-full rounded-none border-ink bg-transparent text-ink hover:bg-ink/5 active:bg-ink/10";

export function SetupForm() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const setup = useSetupInstance();
  const [formError, setFormError] = useState("");
  const [stepIndex, setStepIndex] = useState(0);

  const schema = useMemo(() => createSetupSchema(t), [t]);
  const form = useForm<SetupFormValues>({
    resolver: zodResolver(schema),
    defaultValues: setupDefaults(),
    mode: "onSubmit",
  });

  const localeOptions = SUPPORTED_LOCALES.map((locale) => ({
    value: locale,
    label: LOCALE_ENDONYMS[locale],
  }));

  const step = stepIndex === 0 ? ACCOUNT_STEP : SITE_STEP;
  const isLastStep = stepIndex === STEPS.length - 1;

  // Picking a locale re-renders every label; stale error copy would not follow.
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

  const submitAll = form.handleSubmit(async (values) => {
    setFormError("");
    try {
      const result = await setup.mutateAsync(values);

      // Guards read bootstrap data with `staleTime: "static"`, which ignores
      // invalidation. Drop the cached instance so the next navigation sees the
      // initialized state instead of bouncing back to /setup.
      queryClient.removeQueries({ queryKey: instanceKeys.all });
      queryClient.removeQueries({ queryKey: publicSettingsKeys.all });

      if (!result.session) {
        toast.info(t("auth.setup.signInRequired"));
        void navigate({ to: "/login" });
        return;
      }

      if (result.settingsApplied) {
        toast.success(t("auth.setup.ready"));
      } else {
        toast.info(t("auth.setup.settingsNotAppliedTitle"), t("auth.setup.settingsNotAppliedBody"));
      }
      void navigate({ to: "/" });
    } catch (error) {
      const failure = setupFailureOf(error);

      if (failure.kind === "completed") {
        queryClient.removeQueries({ queryKey: instanceKeys.all });
        toast.info(t("auth.setup.alreadyTitle"), t("auth.setup.alreadyBody"));
        void navigate({ to: "/login" });
        return;
      }

      if (failure.kind === "conflict") {
        setFormError(t("auth.setup.conflict"));
        return;
      }

      if (failure.kind === "rateLimited") {
        setFormError(t("auth.errors.rateLimited", { seconds: failure.retryAfter }));
        return;
      }

      if (failure.kind === "validation") {
        const current = form.getValues();
        let matched = false;
        for (const violation of fieldErrorsOf(error)) {
          if (violation.field in current) {
            form.setError(violation.field as FieldPath<SetupFormValues>, {
              type: "server",
              message: t("auth.validation.checkField"),
            });
            matched = true;
          }
        }
        if (!matched) setFormError(t("error.kinds.validation"));
        return;
      }

      setFormError(t(errorMessageKey(error)));
    }
  });

  const advance = async () => {
    setFormError("");
    const valid = await form.trigger(step.fields, { shouldFocus: true });
    if (valid) setStepIndex((index) => index + 1);
  };

  /** Leave the site step at its defaults; the account step is already valid. */
  const skipSiteSettings = () => {
    setFormError("");
    const defaults = setupDefaults();
    form.setValue("siteTitle", defaults.siteTitle);
    form.setValue("serverUrl", defaults.serverUrl);
    form.setValue("allowRegister", defaults.allowRegister);
    void submitAll();
  };

  const submitting = form.formState.isSubmitting;

  return (
    <form
      noValidate
      aria-busy={submitting}
      onSubmit={(event) => {
        event.preventDefault();
        if (isLastStep) void submitAll();
        else void advance();
      }}
      className="flex flex-col"
    >
      {formError ? (
        <div className="mb-lg">
          <FormAlert>{formError}</FormAlert>
        </div>
      ) : null}

      <fieldset disabled={submitting} className="m-0 flex min-w-0 flex-col border-0 p-0">
        <p role="status" className="sr-only">
          {t("auth.setup.step", { current: stepIndex + 1, total: STEPS.length })}
        </p>

        <div key={stepIndex} className="setup-step flex flex-col gap-lg">
          <div className="flex items-baseline justify-between gap-md border-b border-line pb-sm">
            <h2 className="text-sm leading-tight font-semibold tracking-ui text-ink">
              {t(step.title)}
            </h2>
            <span aria-hidden="true" className="text-xs tabular-nums text-muted">
              {stepIndex + 1} / {STEPS.length}
            </span>
          </div>

          {stepIndex === 0 ? (
            <>
              <TextField
                id="setup-username"
                className={fieldClassName}
                label={t("auth.fields.username")}
                autoComplete="username"
                autoCapitalize="none"
                spellCheck={false}
                required
                autoFocus
                error={form.formState.errors.username?.message}
                {...form.register("username")}
              />
              <PasswordField
                id="setup-password"
                className={fieldClassName}
                label={t("auth.fields.password")}
                autoComplete="new-password"
                required
                error={form.formState.errors.password?.message}
                {...form.register("password")}
              />
              <PasswordField
                id="setup-confirm-password"
                className={fieldClassName}
                label={t("auth.fields.confirmPassword")}
                autoComplete="new-password"
                required
                error={form.formState.errors.confirmPassword?.message}
                {...form.register("confirmPassword")}
              />
              <TextField
                id="setup-email"
                className={fieldClassName}
                label={t("auth.fields.email")}
                type="email"
                inputMode="email"
                autoComplete="email"
                spellCheck={false}
                error={form.formState.errors.email?.message}
                {...form.register("email")}
              />
            </>
          ) : (
            <>
              <TextField
                id="setup-site-title"
                className={fieldClassName}
                label={t("auth.fields.siteTitle")}
                autoComplete="organization"
                required
                autoFocus
                error={form.formState.errors.siteTitle?.message}
                {...form.register("siteTitle")}
              />
              <TextField
                id="setup-server-url"
                className={fieldClassName}
                label={t("auth.fields.serverUrl")}
                type="url"
                inputMode="url"
                autoComplete="url"
                spellCheck={false}
                required
                error={form.formState.errors.serverUrl?.message}
                {...form.register("serverUrl")}
              />

              <Field>
                <FieldLabel>{t("auth.fields.locale")}</FieldLabel>
                <Controller
                  control={form.control}
                  name="locale"
                  render={({ field }) => (
                    <Select
                      id="setup-locale"
                      className={selectClassName}
                      value={field.value}
                      options={localeOptions}
                      onValueChange={(value) => {
                        field.onChange(value);
                        void i18n.changeLanguage(value);
                      }}
                    />
                  )}
                />
              </Field>

              <Field className="flex-row items-center justify-between gap-md">
                <FieldLabel>{t("auth.setup.allowRegister")}</FieldLabel>
                <Controller
                  control={form.control}
                  name="allowRegister"
                  render={({ field }) => (
                    <Switch
                      id="setup-allow-register"
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  )}
                />
              </Field>
            </>
          )}
        </div>

        <div className="mt-xl flex flex-col gap-md">
          {isLastStep ? (
            <>
              <div className="flex gap-sm">
                <Button
                  type="button"
                  variant="ghost"
                  size="lg"
                  className="rounded-none"
                  onClick={() => setStepIndex((index) => index - 1)}
                >
                  <ArrowLeft size={15} aria-hidden="true" />
                  {t("auth.setup.back")}
                </Button>
                <Button
                  type="submit"
                  variant="secondary"
                  size="lg"
                  className={`flex-1 ${submitClassName}`}
                  disabled={submitting}
                >
                  {submitting ? (
                    <>
                      <Loader2
                        size={16}
                        className="animate-spin motion-reduce:animate-none"
                        aria-hidden="true"
                      />
                      {t("auth.setup.submitting")}
                    </>
                  ) : (
                    t("auth.setup.submit")
                  )}
                </Button>
              </div>
              <button
                type="button"
                onClick={skipSiteSettings}
                disabled={submitting}
                className="self-center text-xs text-muted underline decoration-line underline-offset-4 transition-colors hover:text-ink hover:decoration-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
              >
                {t("auth.setup.skip")}
              </button>
            </>
          ) : (
            <Button
              type="submit"
              variant="secondary"
              size="lg"
              className={submitClassName}
              disabled={submitting}
            >
              {t("auth.setup.next")}
            </Button>
          )}
        </div>
      </fieldset>
    </form>
  );
}
