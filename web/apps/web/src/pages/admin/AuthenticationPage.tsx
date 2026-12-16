import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery } from "@tanstack/react-query";
import { Button } from "@ech0/ui/button";
import { Field, FieldDescription, FieldError } from "@ech0/ui/field";
import { Input } from "@ech0/ui/input";
import { SegmentedControl, type SegmentedOption } from "@ech0/ui/segmented-control";
import { Switch } from "@ech0/ui/switch";
import { TagsInput } from "@ech0/ui/tags-input";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Controller, useForm, useWatch, type FieldPath, type UseFormReturn } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { z } from "zod";
import { errorMessageKey, fieldErrorsOf } from "@/api/errors";
import { SegmentedTabs } from "@/app/layouts/SegmentedTabs";
import {
  ApplyStatus,
  SettingsGroup,
  SettingsList,
  SettingsRow,
  SettingsSaveBar,
} from "@/components/admin/Settings";
import { SecretField } from "@/components/admin/SecretField";
import { UnsavedChangesDialog } from "@/components/admin/UnsavedChanges";
import { useUnsavedChanges } from "@/components/admin/useUnsavedChanges";
import { EmptyState } from "@/components/ui/Page";
import { ProviderMark } from "@/features/auth/ui/ProviderMark";
import { settingQuery, useReconcileSetting, useUpdateSetting } from "@/features/settings/api";
import { Check, Copy, Shapes } from "lucide-react";
import { changedFields, isHttpUrl } from "@/features/settings/model";
import { StepUpCancelled, useStepUp } from "@/features/stepUp/context";
import { toast } from "@/lib/toast";
import type { OAuth2Settings, PasskeySettings, SettingWithValue } from "@ech0/api-client";

type AuthenticationTab = "oauth2" | "passkey";

const OAUTH_SCOPES = ["openid", "profile", "email", "offline_access"] as const;

/** The three choices shown to the operator; the wire value stays the identifier. */
type ProviderChoice = "github" | "google" | "custom";

function providerChoice(provider: string): ProviderChoice {
  const id = provider.trim().toLowerCase();
  return id === "github" || id === "google" ? id : "custom";
}

interface ProviderTemplate {
  authUrl: string;
  tokenUrl: string;
  userinfoUrl: string;
  scopes: string;
  isOidc: boolean;
}

/**
 * Endpoints that do not depend on the deployment. Picking one of these
 * providers fills the four fields; every other provider stays manual.
 */
const OAUTH_PROVIDER_TEMPLATES: Record<Exclude<ProviderChoice, "custom">, ProviderTemplate> = {
  github: {
    authUrl: "https://github.com/login/oauth/authorize",
    tokenUrl: "https://github.com/login/oauth/access_token",
    userinfoUrl: "https://api.github.com/user",
    scopes: "read:user",
    isOidc: false,
  },
  google: {
    authUrl: "https://accounts.google.com/o/oauth2/v2/auth",
    tokenUrl: "https://oauth2.googleapis.com/token",
    userinfoUrl: "https://openidconnect.googleapis.com/v1/userinfo",
    scopes: "openid profile email",
    isOidc: true,
  },
};

/** Copies the derived callback URL without a form control that can be edited. */
function CopyButton({ value }: { value: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    try {
      if (!navigator.clipboard) throw new Error("clipboard unavailable");
      await navigator.clipboard.writeText(value);
      setCopied(true);
      toast.success(t("admin.authentication.oauth2.redirectUrl.copied"));
      window.setTimeout(() => setCopied(false), 1600);
    } catch {
      toast.error(t("error.title"), t("admin.authentication.oauth2.redirectUrl.copyFailed"));
    }
  };

  return (
    <Button
      type="button"
      variant="outline"
      size="icon"
      className="shrink-0"
      aria-label={t("admin.authentication.oauth2.redirectUrl.copy")}
      title={t("admin.authentication.oauth2.redirectUrl.copy")}
      onClick={() => void copy()}
    >
      {copied ? <Check size={14} aria-hidden="true" /> : <Copy size={14} aria-hidden="true" />}
    </Button>
  );
}

/** Fills the endpoint fields a preset provider can know without the deployment. */
function applyProviderTemplate(
  form: UseFormReturn<OAuth2Settings>,
  choice: Exclude<ProviderChoice, "custom">,
  origin: string,
) {
  const template = OAUTH_PROVIDER_TEMPLATES[choice];
  form.setValue("authUrl", template.authUrl, { shouldDirty: true });
  form.setValue("tokenUrl", template.tokenUrl, { shouldDirty: true });
  form.setValue("userinfoUrl", template.userinfoUrl, { shouldDirty: true });
  form.setValue("scopes", template.scopes, { shouldDirty: true });
  form.setValue("isOidc", template.isOidc, { shouldDirty: true });
  if (!form.getValues("redirectUrl").trim()) {
    form.setValue("redirectUrl", `${origin}/api/v1/auth/oauth/${choice}/callback`, {
      shouldDirty: true,
    });
  }
}

/**
 * Two independent sign-in groups. Each tab is its own form with its own
 * revision-keyed remount, so a slow apply in one group never touches another.
 */
export function AuthenticationPage() {
  const { t } = useTranslation();
  const [tab, setTab] = useState<AuthenticationTab>("oauth2");
  const [dirtyTabs, setDirtyTabs] = useState<Record<AuthenticationTab, boolean>>({
    oauth2: false,
    passkey: false,
  });

  // One guard for the page: both forms stay mounted so a tab switch keeps
  // staged edits, but only one navigation prompt may appear.
  const dirty = dirtyTabs.oauth2 || dirtyTabs.passkey;
  const blocker = useUnsavedChanges(dirty);
  const reportOAuth2Dirty = useCallback((value: boolean) => {
    setDirtyTabs((previous) =>
      previous.oauth2 === value ? previous : { ...previous, oauth2: value },
    );
  }, []);
  const reportPasskeyDirty = useCallback((value: boolean) => {
    setDirtyTabs((previous) =>
      previous.passkey === value ? previous : { ...previous, passkey: value },
    );
  }, []);

  const tabs = [
    { value: "oauth2" as const, label: t("admin.authentication.tabs.oauth2") },
    { value: "passkey" as const, label: t("admin.authentication.tabs.passkey") },
  ];

  return (
    <div className="flex flex-col gap-lg">
      <SegmentedTabs
        idPrefix="authentication"
        label={t("admin.authentication.title")}
        options={tabs}
        value={tab}
        onValueChange={setTab}
      />

      <div
        id="authentication-panel-oauth2"
        role="tabpanel"
        aria-labelledby="authentication-tab-oauth2"
        hidden={tab !== "oauth2"}
      >
        <OAuth2Panel onDirtyChange={reportOAuth2Dirty} />
      </div>

      <div
        id="authentication-panel-passkey"
        role="tabpanel"
        aria-labelledby="authentication-tab-passkey"
        hidden={tab !== "passkey"}
      >
        <PasskeyPanel onDirtyChange={reportPasskeyDirty} />
      </div>

      <UnsavedChangesDialog blocker={blocker} />
    </div>
  );
}

function QueryFailure({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  const { t } = useTranslation();

  return (
    <div className="flex flex-col items-center gap-sm py-10">
      <p role="alert" className="text-sm text-danger">
        {t(errorMessageKey(error))}
      </p>
      <Button variant="outline" size="sm" onClick={onRetry}>
        {t("error.retry")}
      </Button>
    </div>
  );
}

/* ------------------------------------------------------------------ OAuth2 */

type OAuth2MessageKey =
  | "admin.authentication.errors.required"
  | "admin.authentication.errors.url"
  | "admin.authentication.errors.secretRequired";

function createOAuth2Schema(
  t: (key: OAuth2MessageKey) => string,
  secretStored: boolean,
  clearingSecret: boolean,
) {
  const url = z
    .string()
    .trim()
    .refine((value) => value === "" || isHttpUrl(value), t("admin.authentication.errors.url"));

  return z
    .object({
      enabled: z.boolean(),
      autoProvision: z.boolean(),
      provider: z.string().trim(),
      clientId: z.string().trim(),
      clientSecret: z.string(),
      authUrl: url,
      tokenUrl: url,
      userinfoUrl: url,
      redirectUrl: url,
      scopes: z.string(),
      isOidc: z.boolean(),
      issuer: url,
      jwksUrl: url,
    })
    .superRefine((value, ctx) => {
      if (!value.enabled) return;

      const required = [
        "provider",
        "clientId",
        "authUrl",
        "tokenUrl",
        "userinfoUrl",
        "redirectUrl",
      ] as const;
      for (const field of required) {
        if (!value[field].trim()) {
          ctx.addIssue({
            code: "custom",
            path: [field],
            message: t("admin.authentication.errors.required"),
          });
        }
      }

      if (!value.clientSecret && !(secretStored && !clearingSecret)) {
        ctx.addIssue({
          code: "custom",
          path: ["clientSecret"],
          message: t("admin.authentication.errors.secretRequired"),
        });
      }

      if (value.isOidc && !value.issuer.trim()) {
        ctx.addIssue({
          code: "custom",
          path: ["issuer"],
          message: t("admin.authentication.errors.required"),
        });
      }
    }) satisfies z.ZodType<OAuth2Settings>;
}

function OAuth2Panel({ onDirtyChange }: { onDirtyChange: (value: boolean) => void }) {
  const { t } = useTranslation();
  const query = useQuery(settingQuery("setting.auth.oauth2"));

  if (query.isPending) return <EmptyState label={t("common.loading")} />;
  if (query.isError) {
    return <QueryFailure error={query.error} onRetry={() => void query.refetch()} />;
  }

  return (
    <OAuth2Form key={query.data.revision} setting={query.data} onDirtyChange={onDirtyChange} />
  );
}

interface OAuth2FormProps {
  setting: SettingWithValue<"setting.auth.oauth2">;
  onDirtyChange: (value: boolean) => void;
}

function OAuth2Form({ setting, onDirtyChange }: OAuth2FormProps) {
  const { t } = useTranslation();
  const update = useUpdateSetting("setting.auth.oauth2");
  const reconcile = useReconcileSetting("setting.auth.oauth2");
  const [formError, setFormError] = useState("");
  const [clearingSecret, setClearingSecret] = useState(false);
  const secretStored = Boolean(setting.secretSet?.["clientSecret"]);

  const schema = useMemo(
    () => createOAuth2Schema(t, secretStored, clearingSecret),
    [t, secretStored, clearingSecret],
  );

  const form = useForm<OAuth2Settings>({
    resolver: zodResolver(schema),
    defaultValues: setting.value,
    mode: "onSubmit",
  });

  const dirty = form.formState.isDirty || clearingSecret;
  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);
  const errors = form.formState.errors;
  const origin = typeof window === "undefined" ? "" : window.location.origin;
  const provider = useWatch({ control: form.control, name: "provider" });
  const redirectUrl = `${origin}/api/v1/auth/oauth/${provider.trim() || "github"}/callback`;
  useEffect(() => {
    if (form.getValues("redirectUrl") !== redirectUrl) {
      form.setValue("redirectUrl", redirectUrl);
    }
  }, [form, redirectUrl]);
  const providerOptions = useMemo<SegmentedOption[]>(
    () => [
      { value: "github", label: "GitHub", icon: <ProviderMark id="github" className="size-3.5" /> },
      { value: "google", label: "Google", icon: <ProviderMark id="google" className="size-3.5" /> },
      {
        value: "custom",
        label: t("admin.authentication.oauth2.provider.other"),
        icon: <Shapes className="size-3.5" aria-hidden />,
      },
    ],
    [t],
  );

  const stepUp = useStepUp();

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    const patch = changedFields(
      values,
      form.formState.dirtyFields as Partial<Record<keyof OAuth2Settings, unknown>>,
    );
    if (clearingSecret && !values.clientSecret.trim()) delete patch.clientSecret;
    if (values.redirectUrl !== redirectUrl) patch.redirectUrl = redirectUrl;
    if (Object.keys(patch).length === 0 && !clearingSecret) return;

    try {
      await stepUp.run(
        () =>
          update.mutateAsync({
            patch,
            clearSecrets: clearingSecret ? ["clientSecret"] : undefined,
          }),
        { actions: ["setting.oauth2"] },
      );
    } catch (error) {
      if (error instanceof StepUpCancelled) return;
      const violations = fieldErrorsOf(error);
      let unmatched = violations.length === 0;
      for (const { field, message } of violations) {
        if (field in values) {
          form.setError(field as FieldPath<OAuth2Settings>, { type: "server", message });
        } else {
          unmatched = true;
        }
      }
      if (unmatched) setFormError(t("admin.authentication.errors.saveFailed"));
    }
  });

  return (
    <form onSubmit={onSubmit} noValidate className="flex flex-col gap-md">
      <ApplyStatus
        status={setting.status}
        applyError={setting.applyError}
        retrying={reconcile.isPending}
        onRetry={() => reconcile.mutate()}
      />

      {formError ? (
        <p
          role="alert"
          className="rounded-control border border-danger/40 bg-danger/10 px-md py-sm text-sm text-danger"
        >
          {formError}
        </p>
      ) : null}

      <SettingsSaveBar
        dirty={dirty}
        pending={update.isPending}
        onDiscard={() => {
          form.reset(setting.value);
          setClearingSecret(false);
          setFormError("");
        }}
      />

      <SettingsGroup>
        <SettingsList>
          <SettingsRow
            label={t("admin.authentication.oauth2.enabled.label")}
            description={t("admin.authentication.oauth2.enabled.description")}
            htmlFor="oauth2-enabled"
          >
            <Controller
              control={form.control}
              name="enabled"
              render={({ field }) => (
                <Switch
                  id="oauth2-enabled"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.autoProvision.label")}
            description={t("admin.authentication.oauth2.autoProvision.description")}
            htmlFor="oauth2-autoProvision"
          >
            <Controller
              control={form.control}
              name="autoProvision"
              render={({ field }) => (
                <Switch
                  id="oauth2-autoProvision"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.provider.label")}
            description={t("admin.authentication.oauth2.provider.description")}
          >
            <Field invalid={Boolean(errors.provider)} className="gap-sm">
              <Controller
                control={form.control}
                name="provider"
                render={({ field }) => (
                  <SegmentedControl
                    value={providerChoice(field.value)}
                    onValueChange={(next) => {
                      if (next === "github" || next === "google") {
                        field.onChange(next);
                        applyProviderTemplate(form, next, origin);
                        return;
                      }
                      if (providerChoice(field.value) !== "custom") field.onChange("custom");
                    }}
                    options={providerOptions}
                    aria-label={t("admin.authentication.oauth2.provider.label")}
                  />
                )}
              />
              {providerChoice(provider) === "custom" ? (
                <>
                  <Input
                    id="oauth2-provider"
                    autoComplete="off"
                    placeholder={t("admin.authentication.oauth2.provider.customPlaceholder")}
                    {...form.register("provider")}
                  />
                  <FieldDescription className="break-all">
                    {t("admin.authentication.oauth2.provider.customHint", {
                      url: `${origin}/api/v1/auth/oauth/${provider.trim() || "custom"}/callback`,
                    })}
                  </FieldDescription>
                </>
              ) : null}
              {errors.provider ? <FieldError match>{errors.provider.message}</FieldError> : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.clientId.label")}
            description={t("admin.authentication.oauth2.clientId.description")}
            htmlFor="oauth2-clientId"
          >
            <Field invalid={Boolean(errors.clientId)}>
              <Input id="oauth2-clientId" autoComplete="off" {...form.register("clientId")} />
              {errors.clientId ? <FieldError match>{errors.clientId.message}</FieldError> : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.clientSecret.label")}
            description={t("admin.authentication.oauth2.clientSecret.description")}
            htmlFor="oauth2-clientSecret"
          >
            <Field invalid={Boolean(errors.clientSecret)}>
              <Controller
                control={form.control}
                name="clientSecret"
                render={({ field }) => (
                  <SecretField
                    id="oauth2-clientSecret"
                    aria-invalid={Boolean(errors.clientSecret) || undefined}
                    value={field.value}
                    onChange={field.onChange}
                    stored={secretStored}
                    clearing={clearingSecret}
                    onClearingChange={(clearing) => {
                      if (clearing) {
                        form.setValue("clientSecret", "", {
                          shouldDirty: false,
                          shouldValidate: false,
                        });
                      }
                      setClearingSecret(clearing);
                    }}
                    placeholder="••••••••"
                    storedLabel={t("admin.authentication.secret.stored")}
                    clearLabel={t("admin.authentication.secret.clear")}
                    keepLabel={t("admin.authentication.secret.keep")}
                    clearedLabel={t("admin.authentication.secret.cleared")}
                    showLabel={t("admin.settings.secret.show")}
                    hideLabel={t("admin.settings.secret.hide")}
                  />
                )}
              />
              {errors.clientSecret ? (
                <FieldError match>{errors.clientSecret.message}</FieldError>
              ) : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.authUrl.label")}
            description={t("admin.authentication.oauth2.authUrl.description")}
            htmlFor="oauth2-authUrl"
          >
            <Field invalid={Boolean(errors.authUrl)}>
              <Input
                id="oauth2-authUrl"
                type="url"
                inputMode="url"
                placeholder="https://"
                {...form.register("authUrl")}
              />
              {errors.authUrl ? <FieldError match>{errors.authUrl.message}</FieldError> : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.tokenUrl.label")}
            description={t("admin.authentication.oauth2.tokenUrl.description")}
            htmlFor="oauth2-tokenUrl"
          >
            <Field invalid={Boolean(errors.tokenUrl)}>
              <Input
                id="oauth2-tokenUrl"
                type="url"
                inputMode="url"
                placeholder="https://"
                {...form.register("tokenUrl")}
              />
              {errors.tokenUrl ? <FieldError match>{errors.tokenUrl.message}</FieldError> : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.userinfoUrl.label")}
            description={t("admin.authentication.oauth2.userinfoUrl.description")}
            htmlFor="oauth2-userinfoUrl"
          >
            <Field invalid={Boolean(errors.userinfoUrl)}>
              <Input
                id="oauth2-userinfoUrl"
                type="url"
                inputMode="url"
                placeholder="https://"
                {...form.register("userinfoUrl")}
              />
              {errors.userinfoUrl ? (
                <FieldError match>{errors.userinfoUrl.message}</FieldError>
              ) : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.redirectUrl.label")}
            description={t("admin.authentication.oauth2.redirectUrl.description")}
            orientation="stacked"
          >
            <div className="flex items-center gap-xs">
              <Input
                type="url"
                inputMode="url"
                readOnly
                value={redirectUrl}
                aria-label={t("admin.authentication.oauth2.redirectUrl.label")}
                className="font-mono text-[13px]"
                onFocus={(event) => event.currentTarget.select()}
              />
              <CopyButton value={redirectUrl} />
            </div>
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.scopes.label")}
            description={t("admin.authentication.oauth2.scopes.description")}
            htmlFor="oauth2-scopes"
          >
            <Controller
              control={form.control}
              name="scopes"
              render={({ field }) => (
                <TagsInput
                  id="oauth2-scopes"
                  values={field.value.split(/\s+/).filter(Boolean)}
                  onValuesChange={(values) => field.onChange(values.join(" "))}
                  suggestions={OAUTH_SCOPES}
                  placeholder={t("admin.authentication.oauth2.scopes.placeholder")}
                  removeLabel={(value) => t("admin.settings.tags.remove", { value })}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.isOidc.label")}
            description={t("admin.authentication.oauth2.isOidc.description")}
            htmlFor="oauth2-isOidc"
          >
            <Controller
              control={form.control}
              name="isOidc"
              render={({ field }) => (
                <Switch id="oauth2-isOidc" checked={field.value} onCheckedChange={field.onChange} />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.issuer.label")}
            description={t("admin.authentication.oauth2.issuer.description")}
            htmlFor="oauth2-issuer"
          >
            <Field invalid={Boolean(errors.issuer)}>
              <Input
                id="oauth2-issuer"
                type="url"
                inputMode="url"
                placeholder="https://"
                {...form.register("issuer")}
              />
              {errors.issuer ? <FieldError match>{errors.issuer.message}</FieldError> : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.oauth2.jwksUrl.label")}
            description={t("admin.authentication.oauth2.jwksUrl.description")}
            htmlFor="oauth2-jwksUrl"
          >
            <Field invalid={Boolean(errors.jwksUrl)}>
              <Input
                id="oauth2-jwksUrl"
                type="url"
                inputMode="url"
                placeholder="https://"
                {...form.register("jwksUrl")}
              />
              {errors.jwksUrl ? <FieldError match>{errors.jwksUrl.message}</FieldError> : null}
            </Field>
          </SettingsRow>
        </SettingsList>
      </SettingsGroup>
    </form>
  );
}

/* ----------------------------------------------------------------- Passkey */

type PasskeyMessageKey =
  | "admin.authentication.errors.required"
  | "admin.authentication.errors.rpOrigins";

function createPasskeySchema(t: (key: PasskeyMessageKey) => string) {
  return z
    .object({
      enabled: z.boolean(),
      rpDisplayName: z.string().trim(),
      rpId: z.string().trim(),
      rpOrigins: z.string(),
    })
    .superRefine((value, ctx) => {
      if (!value.enabled) return;

      if (!value.rpId) {
        ctx.addIssue({
          code: "custom",
          path: ["rpId"],
          message: t("admin.authentication.errors.required"),
        });
      }

      const origins = value.rpOrigins
        .split(",")
        .map((origin) => origin.trim())
        .filter(Boolean);
      if (origins.length === 0) {
        ctx.addIssue({
          code: "custom",
          path: ["rpOrigins"],
          message: t("admin.authentication.errors.required"),
        });
      } else if (origins.some((origin) => !isHttpUrl(origin))) {
        ctx.addIssue({
          code: "custom",
          path: ["rpOrigins"],
          message: t("admin.authentication.errors.rpOrigins"),
        });
      }
    }) satisfies z.ZodType<PasskeySettings>;
}

function PasskeyPanel({ onDirtyChange }: { onDirtyChange: (value: boolean) => void }) {
  const { t } = useTranslation();
  const query = useQuery(settingQuery("setting.auth.passkey"));

  if (query.isPending) return <EmptyState label={t("common.loading")} />;
  if (query.isError) {
    return <QueryFailure error={query.error} onRetry={() => void query.refetch()} />;
  }

  return (
    <PasskeyForm key={query.data.revision} setting={query.data} onDirtyChange={onDirtyChange} />
  );
}

interface PasskeyFormProps {
  setting: SettingWithValue<"setting.auth.passkey">;
  onDirtyChange: (value: boolean) => void;
}

function PasskeyForm({ setting, onDirtyChange }: PasskeyFormProps) {
  const { t } = useTranslation();
  const update = useUpdateSetting("setting.auth.passkey");
  const reconcile = useReconcileSetting("setting.auth.passkey");
  const [formError, setFormError] = useState("");
  const schema = useMemo(() => createPasskeySchema(t), [t]);

  const form = useForm<PasskeySettings>({
    resolver: zodResolver(schema),
    defaultValues: setting.value,
    mode: "onSubmit",
  });

  const rpId = useWatch({ control: form.control, name: "rpId" });
  const rpOrigins = useWatch({ control: form.control, name: "rpOrigins" });
  const dirty = form.formState.isDirty;
  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);
  const errors = form.formState.errors;
  const origin = typeof window === "undefined" ? "" : window.location.origin;
  const host = typeof window === "undefined" ? "" : window.location.hostname;
  const originSuggestions = [
    origin,
    rpId ? `https://${rpId}` : "",
    rpId ? `https://www.${rpId}` : "",
  ].filter(Boolean);

  const stepUp = useStepUp();

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    const patch = changedFields(
      values,
      form.formState.dirtyFields as Partial<Record<keyof PasskeySettings, unknown>>,
    );
    if (Object.keys(patch).length === 0) return;

    try {
      await stepUp.run(() => update.mutateAsync({ patch }), {
        actions: ["setting.passkey"],
      });
    } catch (error) {
      if (error instanceof StepUpCancelled) return;
      const violations = fieldErrorsOf(error);
      let unmatched = violations.length === 0;
      for (const { field, message } of violations) {
        if (field in values) {
          form.setError(field as FieldPath<PasskeySettings>, { type: "server", message });
        } else {
          unmatched = true;
        }
      }
      if (unmatched) setFormError(t("admin.authentication.errors.saveFailed"));
    }
  });

  return (
    <form onSubmit={onSubmit} noValidate className="flex flex-col gap-md">
      <ApplyStatus
        status={setting.status}
        applyError={setting.applyError}
        retrying={reconcile.isPending}
        onRetry={() => reconcile.mutate()}
      />

      {formError ? (
        <p
          role="alert"
          className="rounded-control border border-danger/40 bg-danger/10 px-md py-sm text-sm text-danger"
        >
          {formError}
        </p>
      ) : null}

      <SettingsSaveBar
        dirty={dirty}
        pending={update.isPending}
        onDiscard={() => {
          form.reset(setting.value);
          setFormError("");
        }}
      />

      <SettingsGroup>
        <SettingsList>
          <SettingsRow
            label={t("admin.authentication.passkey.enabled.label")}
            description={t("admin.authentication.passkey.enabled.description")}
            htmlFor="passkey-enabled"
          >
            <Controller
              control={form.control}
              name="enabled"
              render={({ field }) => (
                <Switch
                  id="passkey-enabled"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.passkey.rpName.label")}
            description={t("admin.authentication.passkey.rpName.description")}
            htmlFor="passkey-rpDisplayName"
          >
            <Input
              id="passkey-rpDisplayName"
              autoComplete="off"
              {...form.register("rpDisplayName")}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.passkey.rpId.label")}
            description={t("admin.authentication.passkey.rpId.description")}
            htmlFor="passkey-rpId"
          >
            <Field invalid={Boolean(errors.rpId)}>
              <Input
                id="passkey-rpId"
                autoComplete="off"
                placeholder={host}
                {...form.register("rpId")}
              />
              <div className="flex flex-wrap items-center gap-xs">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    if (!form.getValues("rpId").trim() && host) {
                      form.setValue("rpId", host, { shouldDirty: true, shouldValidate: true });
                    }
                    if (!form.getValues("rpOrigins").trim() && origin) {
                      form.setValue("rpOrigins", origin, {
                        shouldDirty: true,
                        shouldValidate: true,
                      });
                    }
                  }}
                  disabled={rpId.trim() !== "" && rpOrigins.trim() !== ""}
                >
                  {t("admin.authentication.passkey.autofill")}
                </Button>
                <span className="text-xs leading-relaxed text-muted">
                  {t("admin.authentication.passkey.autofillHint", { origin })}
                </span>
              </div>
              {errors.rpId ? <FieldError match>{errors.rpId.message}</FieldError> : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.authentication.passkey.rpOrigins.label")}
            description={t("admin.authentication.passkey.rpOrigins.description")}
            htmlFor="passkey-rpOrigins"
          >
            <Field invalid={Boolean(errors.rpOrigins)}>
              <Controller
                control={form.control}
                name="rpOrigins"
                render={({ field }) => (
                  <TagsInput
                    id="passkey-rpOrigins"
                    values={field.value
                      .split(",")
                      .map((value) => value.trim())
                      .filter(Boolean)}
                    onValuesChange={(values) => field.onChange(values.join(", "))}
                    suggestions={originSuggestions}
                    placeholder={t("admin.authentication.passkey.rpOrigins.placeholder")}
                    removeLabel={(value) => t("admin.settings.tags.remove", { value })}
                  />
                )}
              />
              <FieldDescription>
                {t("admin.authentication.passkey.rpOrigins.hint")}
              </FieldDescription>
              <p className="text-xs leading-relaxed text-muted">
                {t("admin.authentication.passkey.rpOrigins.warning")}
              </p>
              {errors.rpOrigins ? <FieldError match>{errors.rpOrigins.message}</FieldError> : null}
            </Field>
          </SettingsRow>
        </SettingsList>
      </SettingsGroup>
    </form>
  );
}
