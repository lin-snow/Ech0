import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Button } from "@ech0/ui/button";
import { Combobox } from "@ech0/ui/combobox";
import { Field, FieldError } from "@ech0/ui/field";
import { Input } from "@ech0/ui/input";
import { NumberField } from "@ech0/ui/number-field";
import { SegmentedControl } from "@ech0/ui/segmented-control";
import { Switch } from "@ech0/ui/switch";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Controller, useForm, useWatch, type FieldPath } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { z } from "zod";
import { api } from "@/api/client";
import { errorMessageKey, fieldErrorsOf, isApiError } from "@/api/errors";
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
import { settingQuery, useReconcileSetting, useUpdateSetting } from "@/features/settings/api";
import { changedFields } from "@/features/settings/model";
import { toast } from "@/lib/toast";
import type { MailSettings, NotificationSettings, SettingWithValue } from "@ech0/api-client";

type NotificationsTab = "mail" | "policy";

/** Common SMTP hosts stay suggestions; self-hosted servers remain free-form. */
const SMTP_HOSTS = [
  "smtp.gmail.com",
  "smtp.qq.com",
  "smtp.163.com",
  "smtp-mail.outlook.com",
  "smtp.mail.me.com",
] as const;

/**
 * Mail transport and site policy are independent groups. Each tab keeps its own
 * staged form and applies only its dirty fields.
 */
export function NotificationsPage() {
  const { t } = useTranslation();
  const [tab, setTab] = useState<NotificationsTab>("mail");
  const [dirtyTabs, setDirtyTabs] = useState<Record<NotificationsTab, boolean>>({
    mail: false,
    policy: false,
  });

  // Both forms stay mounted so a tab switch keeps staged edits; one page-level
  // guard prevents duplicate navigation prompts.
  const dirty = dirtyTabs.mail || dirtyTabs.policy;
  const blocker = useUnsavedChanges(dirty);
  const reportMailDirty = useCallback((value: boolean) => {
    setDirtyTabs((previous) => (previous.mail === value ? previous : { ...previous, mail: value }));
  }, []);
  const reportPolicyDirty = useCallback((value: boolean) => {
    setDirtyTabs((previous) =>
      previous.policy === value ? previous : { ...previous, policy: value },
    );
  }, []);

  const tabs = [
    { value: "mail" as const, label: t("admin.notifications.tabs.mail") },
    { value: "policy" as const, label: t("admin.notifications.tabs.policy") },
  ];

  return (
    <div className="flex flex-col gap-lg">
      <SegmentedTabs
        idPrefix="admin-notifications"
        label={t("admin.notifications.title")}
        options={tabs}
        value={tab}
        onValueChange={setTab}
      />

      <div
        id="admin-notifications-panel-mail"
        role="tabpanel"
        aria-labelledby="admin-notifications-tab-mail"
        hidden={tab !== "mail"}
      >
        <MailPanel onDirtyChange={reportMailDirty} />
      </div>

      <div
        id="admin-notifications-panel-policy"
        role="tabpanel"
        aria-labelledby="admin-notifications-tab-policy"
        hidden={tab !== "policy"}
      >
        <PolicyPanel onDirtyChange={reportPolicyDirty} />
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

/* -------------------------------------------------------------------- Mail */

type MailMessageKey =
  | "admin.notifications.errors.number"
  | "admin.notifications.errors.port"
  | "admin.notifications.errors.timeout"
  | "admin.notifications.errors.host"
  | "admin.notifications.errors.from"
  | "admin.notifications.errors.fromInvalid";

function createMailSchema(t: (key: MailMessageKey) => string) {
  return z
    .object({
      enabled: z.boolean(),
      host: z.string().trim(),
      port: z
        .number(t("admin.notifications.errors.number"))
        .int(t("admin.notifications.errors.port"))
        .min(1, t("admin.notifications.errors.port"))
        .max(65535, t("admin.notifications.errors.port")),
      username: z.string(),
      password: z.string(),
      from: z.string().trim(),
      fromName: z.string(),
      tls: z.string(),
      timeoutSeconds: z
        .number(t("admin.notifications.errors.number"))
        .int(t("admin.notifications.errors.timeout"))
        .min(1, t("admin.notifications.errors.timeout"))
        .max(300, t("admin.notifications.errors.timeout")),
    })
    .superRefine((value, ctx) => {
      if (!value.enabled) return;

      if (!value.host) {
        ctx.addIssue({
          code: "custom",
          path: ["host"],
          message: t("admin.notifications.errors.host"),
        });
      }
      if (!value.from) {
        ctx.addIssue({
          code: "custom",
          path: ["from"],
          message: t("admin.notifications.errors.from"),
        });
      } else if (!z.email().safeParse(value.from).success) {
        ctx.addIssue({
          code: "custom",
          path: ["from"],
          message: t("admin.notifications.errors.fromInvalid"),
        });
      }
    }) satisfies z.ZodType<MailSettings>;
}

function MailPanel({ onDirtyChange }: { onDirtyChange: (value: boolean) => void }) {
  const { t } = useTranslation();
  const query = useQuery(settingQuery("setting.mail"));

  if (query.isPending) return <EmptyState label={t("common.loading")} />;
  if (query.isError) {
    return <QueryFailure error={query.error} onRetry={() => void query.refetch()} />;
  }

  return <MailForm key={query.data.revision} setting={query.data} onDirtyChange={onDirtyChange} />;
}

interface MailFormProps {
  setting: SettingWithValue<"setting.mail">;
  onDirtyChange: (value: boolean) => void;
}

function MailForm({ setting, onDirtyChange }: MailFormProps) {
  const { t } = useTranslation();
  const update = useUpdateSetting("setting.mail");
  const reconcile = useReconcileSetting("setting.mail");
  const [formError, setFormError] = useState("");
  const [clearingSecret, setClearingSecret] = useState(false);
  const secretStored = Boolean(setting.secretSet?.["password"]);
  const schema = useMemo(() => createMailSchema(t), [t]);

  const test = useMutation({
    mutationFn: () => api.notifications.test(),
    onSuccess: () => {
      toast.success(t("admin.notifications.toasts.testSent"));
    },
    onError: (error) => {
      // A failed precondition means mail or the account address is missing;
      // the generic category copy would only say "check the format".
      const precondition =
        isApiError(error) && (error.code === 9 || error.reason === "PRECONDITION_FAILED");
      toast.error(
        t("error.title"),
        t(precondition ? "admin.notifications.errors.testPrecondition" : errorMessageKey(error)),
      );
    },
  });

  const tlsOptions = useMemo(() => {
    const options = [
      { value: "mandatory", label: t("admin.notifications.fields.tls.mandatory") },
      { value: "opportunistic", label: t("admin.notifications.fields.tls.opportunistic") },
    ];
    const current = setting.value.tls;
    if (current && current !== "mandatory" && current !== "opportunistic") {
      options.push({ value: current, label: current });
    }
    return options;
  }, [t, setting.value.tls]);

  const form = useForm<MailSettings>({
    resolver: zodResolver(schema),
    // An empty stored value means the instance never chose; show the usual default.
    defaultValues: { ...setting.value, tls: setting.value.tls || "opportunistic" },
    mode: "onSubmit",
  });

  const dirty = form.formState.isDirty || clearingSecret;
  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);
  const errors = form.formState.errors;

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    const patch = changedFields(
      values,
      form.formState.dirtyFields as Partial<Record<keyof MailSettings, unknown>>,
    );
    if (clearingSecret && !values.password) delete patch.password;
    if (Object.keys(patch).length === 0 && !clearingSecret) return;

    try {
      await update.mutateAsync({
        patch,
        clearSecrets: clearingSecret ? ["password"] : undefined,
      });
    } catch (error) {
      const violations = fieldErrorsOf(error);
      let unmatched = violations.length === 0;
      for (const { field, message } of violations) {
        if (field in values) {
          form.setError(field as FieldPath<MailSettings>, { type: "server", message });
        } else {
          unmatched = true;
        }
      }
      if (unmatched) setFormError(t("admin.notifications.errors.saveFailed"));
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
          form.reset({ ...setting.value, tls: setting.value.tls || "opportunistic" });
          setClearingSecret(false);
          setFormError("");
        }}
      />

      <SettingsGroup>
        <SettingsList>
          <SettingsRow
            label={t("admin.notifications.fields.enabled.label")}
            description={t("admin.notifications.fields.enabled.description")}
            htmlFor="mail-enabled"
          >
            <Controller
              control={form.control}
              name="enabled"
              render={({ field }) => (
                <Switch id="mail-enabled" checked={field.value} onCheckedChange={field.onChange} />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.notifications.fields.host.label")}
            description={t("admin.notifications.fields.host.description")}
            htmlFor="mail-host"
          >
            <Controller
              control={form.control}
              name="host"
              render={({ field }) => (
                <Field invalid={Boolean(errors.host)}>
                  <Combobox
                    id="mail-host"
                    value={field.value}
                    onValueChange={field.onChange}
                    options={SMTP_HOSTS}
                    placeholder="smtp.example.com"
                    emptyLabel={t("admin.settings.combobox.empty")}
                    clearLabel={t("admin.settings.combobox.clear")}
                  />
                  <FieldError>{errors.host?.message}</FieldError>
                </Field>
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.notifications.fields.port.label")}
            description={t("admin.notifications.fields.port.description")}
            htmlFor="mail-port"
          >
            <Controller
              control={form.control}
              name="port"
              render={({ field }) => (
                <Field invalid={Boolean(errors.port)}>
                  <NumberField
                    id="mail-port"
                    value={field.value}
                    onValueChange={(next) => field.onChange(next ?? Number.NaN)}
                    min={1}
                    max={65535}
                    decrementLabel={t("admin.settings.number.decrease")}
                    incrementLabel={t("admin.settings.number.increase")}
                  />
                  <FieldError>{errors.port?.message}</FieldError>
                </Field>
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.notifications.fields.tls.label")}
            description={t("admin.notifications.fields.tls.description")}
          >
            <Controller
              control={form.control}
              name="tls"
              render={({ field }) => (
                <SegmentedControl
                  value={field.value}
                  onValueChange={field.onChange}
                  options={tlsOptions}
                  aria-label={t("admin.notifications.fields.tls.label")}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.notifications.fields.username.label")}
            description={t("admin.notifications.fields.username.description")}
            htmlFor="mail-username"
          >
            <Field invalid={Boolean(errors.username)}>
              <Input
                id="mail-username"
                autoComplete="username"
                aria-invalid={Boolean(errors.username) || undefined}
                {...form.register("username")}
              />
              <FieldError>{errors.username?.message}</FieldError>
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.notifications.fields.password.label")}
            description={t("admin.notifications.fields.password.description")}
            htmlFor="mail-password"
          >
            <Controller
              control={form.control}
              name="password"
              render={({ field }) => (
                <Field invalid={Boolean(errors.password)}>
                  <SecretField
                    id="mail-password"
                    value={field.value}
                    onChange={field.onChange}
                    aria-invalid={Boolean(errors.password) || undefined}
                    stored={secretStored}
                    clearing={clearingSecret}
                    onClearingChange={(clearing) => {
                      if (clearing) {
                        form.setValue("password", "", {
                          shouldDirty: false,
                          shouldValidate: false,
                        });
                      }
                      setClearingSecret(clearing);
                    }}
                    placeholder="••••••••"
                    storedLabel={t("admin.notifications.secret.stored")}
                    clearLabel={t("admin.notifications.secret.clear")}
                    keepLabel={t("admin.notifications.secret.keep")}
                    clearedLabel={t("admin.notifications.secret.cleared")}
                    showLabel={t("admin.settings.secret.show")}
                    hideLabel={t("admin.settings.secret.hide")}
                  />
                  <FieldError>{errors.password?.message}</FieldError>
                </Field>
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.notifications.fields.fromName.label")}
            description={t("admin.notifications.fields.fromName.description")}
            htmlFor="mail-fromName"
          >
            <Field invalid={Boolean(errors.fromName)}>
              <Input
                id="mail-fromName"
                autoComplete="off"
                aria-invalid={Boolean(errors.fromName) || undefined}
                {...form.register("fromName")}
              />
              <FieldError>{errors.fromName?.message}</FieldError>
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.notifications.fields.from.label")}
            description={t("admin.notifications.fields.from.description")}
            htmlFor="mail-from"
          >
            <Field invalid={Boolean(errors.from)}>
              <Input
                id="mail-from"
                type="email"
                autoComplete="email"
                placeholder="no-reply@example.com"
                aria-invalid={Boolean(errors.from) || undefined}
                {...form.register("from")}
              />
              <FieldError>{errors.from?.message}</FieldError>
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.notifications.fields.timeoutSeconds.label")}
            description={t("admin.notifications.fields.timeoutSeconds.description")}
            htmlFor="mail-timeoutSeconds"
          >
            <Controller
              control={form.control}
              name="timeoutSeconds"
              render={({ field }) => (
                <Field invalid={Boolean(errors.timeoutSeconds)}>
                  <NumberField
                    id="mail-timeoutSeconds"
                    value={field.value}
                    onValueChange={(next) => field.onChange(next ?? Number.NaN)}
                    min={1}
                    max={300}
                    suffix="s"
                    decrementLabel={t("admin.settings.number.decrease")}
                    incrementLabel={t("admin.settings.number.increase")}
                  />
                  <FieldError>{errors.timeoutSeconds?.message}</FieldError>
                </Field>
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.notifications.actions.test")}
            description={t("admin.notifications.actions.testDescription")}
          >
            <div className="flex flex-col gap-xs">
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={test.isPending || !setting.value.enabled}
                onClick={() => test.mutate()}
              >
                {test.isPending
                  ? t("admin.notifications.actions.testing")
                  : t("admin.notifications.actions.test")}
              </Button>
              {setting.value.enabled ? null : (
                <p className="text-xs leading-relaxed text-muted">
                  {t("admin.notifications.dependencies.testDisabled")}
                </p>
              )}
            </div>
          </SettingsRow>
        </SettingsList>
      </SettingsGroup>
    </form>
  );
}

/* ------------------------------------------------------------------ Policy */

function createPolicySchema() {
  return z.object({
    inAppEnabled: z.boolean(),
    emailEnabled: z.boolean(),
    emailComment: z.boolean(),
  }) satisfies z.ZodType<NotificationSettings>;
}

function PolicyPanel({ onDirtyChange }: { onDirtyChange: (value: boolean) => void }) {
  const { t } = useTranslation();
  const mail = useQuery(settingQuery("setting.mail"));
  const notification = useQuery(settingQuery("setting.notification"));

  if (mail.isPending || notification.isPending) {
    return <EmptyState label={t("common.loading")} />;
  }
  if (mail.isError) {
    return <QueryFailure error={mail.error} onRetry={() => void mail.refetch()} />;
  }
  if (notification.isError) {
    return <QueryFailure error={notification.error} onRetry={() => void notification.refetch()} />;
  }

  return (
    <PolicyForm
      key={notification.data.revision}
      setting={notification.data}
      mailEnabled={mail.data.value.enabled}
      onDirtyChange={onDirtyChange}
    />
  );
}

interface PolicyFormProps {
  setting: SettingWithValue<"setting.notification">;
  mailEnabled: boolean;
  onDirtyChange: (value: boolean) => void;
}

function PolicyForm({ setting, mailEnabled, onDirtyChange }: PolicyFormProps) {
  const { t } = useTranslation();
  const update = useUpdateSetting("setting.notification");
  const reconcile = useReconcileSetting("setting.notification");
  const [formError, setFormError] = useState("");
  const schema = useMemo(() => createPolicySchema(), []);

  const form = useForm<NotificationSettings>({
    resolver: zodResolver(schema),
    defaultValues: setting.value,
    mode: "onSubmit",
  });

  const emailEnabled = useWatch({ control: form.control, name: "emailEnabled" });
  const dirty = form.formState.isDirty;
  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    const patch = changedFields(
      values,
      form.formState.dirtyFields as Partial<Record<keyof NotificationSettings, unknown>>,
    );
    if (Object.keys(patch).length === 0) return;

    try {
      await update.mutateAsync({ patch });
    } catch (error) {
      const violations = fieldErrorsOf(error);
      let unmatched = violations.length === 0;
      for (const { field, message } of violations) {
        if (field in values) {
          form.setError(field as FieldPath<NotificationSettings>, { type: "server", message });
        } else {
          unmatched = true;
        }
      }
      if (unmatched) setFormError(t("admin.notifications.errors.saveFailed"));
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

      <SettingsGroup title={t("admin.notifications.groups.channels")}>
        <SettingsList>
          <SettingsRow
            label={t("admin.notifications.fields.inAppEnabled.label")}
            description={t("admin.notifications.fields.inAppEnabled.description")}
            htmlFor="policy-inAppEnabled"
          >
            <Controller
              control={form.control}
              name="inAppEnabled"
              render={({ field }) => (
                <Switch
                  id="policy-inAppEnabled"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.notifications.fields.emailEnabled.label")}
            description={t("admin.notifications.fields.emailEnabled.description")}
            htmlFor="policy-emailEnabled"
          >
            <div className="flex flex-col gap-xs">
              <Controller
                control={form.control}
                name="emailEnabled"
                render={({ field }) => (
                  <Switch
                    id="policy-emailEnabled"
                    checked={field.value}
                    disabled={!mailEnabled}
                    onCheckedChange={(next) => {
                      field.onChange(next);
                      if (!next && form.getValues("emailComment")) {
                        form.setValue("emailComment", false, {
                          shouldDirty: true,
                          shouldValidate: true,
                        });
                      }
                    }}
                  />
                )}
              />
              {!mailEnabled ? (
                <p className="text-xs leading-relaxed text-muted">
                  {t("admin.notifications.dependencies.mailDisabled")}
                </p>
              ) : null}
            </div>
          </SettingsRow>
        </SettingsList>
      </SettingsGroup>

      <SettingsGroup title={t("admin.notifications.groups.triggers")}>
        <SettingsList>
          <SettingsRow
            label={t("admin.notifications.fields.emailComment.label")}
            description={t("admin.notifications.fields.emailComment.description")}
            htmlFor="policy-emailComment"
          >
            <div className="flex flex-col gap-xs">
              <Controller
                control={form.control}
                name="emailComment"
                render={({ field }) => (
                  <Switch
                    id="policy-emailComment"
                    checked={field.value}
                    disabled={!mailEnabled || !emailEnabled}
                    onCheckedChange={field.onChange}
                  />
                )}
              />
              {mailEnabled && !emailEnabled ? (
                <p className="text-xs leading-relaxed text-muted">
                  {t("admin.notifications.dependencies.emailComment")}
                </p>
              ) : null}
            </div>
          </SettingsRow>
        </SettingsList>
      </SettingsGroup>
    </form>
  );
}
