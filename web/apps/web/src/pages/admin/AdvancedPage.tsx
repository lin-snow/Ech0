import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery } from "@tanstack/react-query";
import { Button } from "@ech0/ui/button";
import { Field, FieldError } from "@ech0/ui/field";
import { Input } from "@ech0/ui/input";
import { Slider } from "@ech0/ui/slider";
import { Select } from "@ech0/ui/select";
import { Switch } from "@ech0/ui/switch";
import { TagsInput } from "@ech0/ui/tags-input";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Controller, useForm, useWatch, type FieldPath } from "react-hook-form";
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
import { ScheduleField } from "@/components/admin/ScheduleField";
import { UnsavedChangesDialog } from "@/components/admin/UnsavedChanges";
import { useUnsavedChanges } from "@/components/admin/useUnsavedChanges";
import { EmptyState } from "@/components/ui/Page";
import {
  backupSettingQuery,
  captchaSettingQuery,
  egressSettingQuery,
  useAdminSettingReconcile,
  useAdminSettingSave,
} from "@/features/adminStorage/api";
import { changedFields } from "@/features/settings/model";
import { toast } from "@/lib/toast";
import type {
  BackupSettings,
  CaptchaSettings,
  EgressSettings,
  SettingWithValue,
} from "@ech0/api-client";

type AdvancedTab = "egress" | "snapshot" | "captcha";

type EgressErrorKey =
  | "admin.advanced.errors.urlRequired"
  | "admin.advanced.errors.urlInvalid"
  | "admin.advanced.errors.usernameRequired";

type SnapshotErrorKey = "admin.advanced.errors.cronRequired" | "admin.advanced.errors.cronFields";

/**
 * Only the two knobs the panel exposes: backups land in the fixed directory
 * under the data root with the fixed retention, so those two fields never
 * reach the form.
 */
type SnapshotFormValues = Pick<BackupSettings, "enabled" | "cron">;

const PROXY_SCHEMES = new Set(["http:", "https:", "socks5:", "socks5h:"]);

/** Mirror the server's explicit proxy rule: absolute URL, no embedded credentials. */
function isProxyUrl(value: string): boolean {
  try {
    const url = new URL(value);
    return (
      PROXY_SCHEMES.has(url.protocol) &&
      url.hostname !== "" &&
      url.username === "" &&
      url.password === ""
    );
  } catch {
    return false;
  }
}

function createEgressSettingsSchema(t: (key: EgressErrorKey) => string) {
  return z
    .object({
      mode: z.enum(["inherit", "direct", "proxy"]),
      url: z.string(),
      username: z.string(),
      password: z.string(),
      noProxy: z.string(),
      bypassPrivate: z.boolean(),
    })
    .superRefine((value, ctx) => {
      if (value.mode !== "proxy") return;

      const url = value.url.trim();
      if (url === "") {
        ctx.addIssue({
          code: "custom",
          path: ["url"],
          message: t("admin.advanced.errors.urlRequired"),
        });
      } else if (!isProxyUrl(url)) {
        ctx.addIssue({
          code: "custom",
          path: ["url"],
          message: t("admin.advanced.errors.urlInvalid"),
        });
      }

      if (value.password.trim() !== "" && value.username.trim() === "") {
        ctx.addIssue({
          code: "custom",
          path: ["username"],
          message: t("admin.advanced.errors.usernameRequired"),
        });
      }
    }) satisfies z.ZodType<EgressSettings>;
}

function createSnapshotSettingsSchema(t: (key: SnapshotErrorKey) => string) {
  return z
    .object({
      enabled: z.boolean(),
      cron: z.string(),
    })
    .superRefine((value, ctx) => {
      if (!value.enabled) return;

      const cron = value.cron.trim();
      if (cron === "") {
        ctx.addIssue({
          code: "custom",
          path: ["cron"],
          message: t("admin.advanced.errors.cronRequired"),
        });
      } else if (cron.split(/\s+/).length < 5) {
        ctx.addIssue({
          code: "custom",
          path: ["cron"],
          message: t("admin.advanced.errors.cronFields"),
        });
      }
    }) satisfies z.ZodType<SnapshotFormValues>;
}

function QueryError({
  error,
  retrying,
  onRetry,
}: {
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
}) {
  const { t } = useTranslation();

  return (
    <div className="flex flex-col items-center gap-sm py-10">
      <p role="alert" className="text-sm text-danger">
        {t(errorMessageKey(error))}
      </p>
      <Button type="button" variant="outline" size="sm" disabled={retrying} onClick={onRetry}>
        {retrying ? t("common.retrying") : t("error.retry")}
      </Button>
    </div>
  );
}

/**
 * Outbound network, snapshot scheduling, and the challenge that guards sign-in.
 * The groups are independent forms, each with its own staged state: switching
 * tabs never shares a patch.
 */
export function AdvancedPage() {
  const { t } = useTranslation();
  const egress = useQuery(egressSettingQuery);
  const snapshot = useQuery(backupSettingQuery);
  const captcha = useQuery(captchaSettingQuery);
  const [tab, setTab] = useState<AdvancedTab>("egress");
  const [dirtyTabs, setDirtyTabs] = useState<Record<AdvancedTab, boolean>>({
    egress: false,
    snapshot: false,
    captcha: false,
  });

  // One page-level guard: a hidden tab still holds staged edits, so leaving the
  // page must warn even when the other tab is the one on screen.
  const blocked = useUnsavedChanges(dirtyTabs.egress || dirtyTabs.snapshot || dirtyTabs.captcha);
  const reportEgressDirty = useCallback((value: boolean) => {
    setDirtyTabs((previous) =>
      previous.egress === value ? previous : { ...previous, egress: value },
    );
  }, []);
  const reportSnapshotDirty = useCallback((value: boolean) => {
    setDirtyTabs((previous) =>
      previous.snapshot === value ? previous : { ...previous, snapshot: value },
    );
  }, []);
  const reportCaptchaDirty = useCallback((value: boolean) => {
    setDirtyTabs((previous) =>
      previous.captcha === value ? previous : { ...previous, captcha: value },
    );
  }, []);

  const tabs = [
    { value: "egress" as const, label: t("admin.advanced.tabs.egress") },
    { value: "snapshot" as const, label: t("admin.advanced.tabs.snapshot") },
    { value: "captcha" as const, label: t("admin.advanced.tabs.captcha") },
  ];

  if (egress.isPending || snapshot.isPending || captcha.isPending) {
    return <EmptyState label={t("common.loading")} />;
  }

  if (egress.isError) {
    return (
      <QueryError
        error={egress.error}
        retrying={egress.isFetching}
        onRetry={() => void egress.refetch()}
      />
    );
  }
  if (snapshot.isError) {
    return (
      <QueryError
        error={snapshot.error}
        retrying={snapshot.isFetching}
        onRetry={() => void snapshot.refetch()}
      />
    );
  }
  if (captcha.isError) {
    return (
      <QueryError
        error={captcha.error}
        retrying={captcha.isFetching}
        onRetry={() => void captcha.refetch()}
      />
    );
  }

  return (
    <div className="flex flex-col gap-lg">
      <SegmentedTabs
        idPrefix="advanced"
        label={t("admin.advanced.title")}
        options={tabs}
        value={tab}
        onValueChange={setTab}
      />

      <div
        id="advanced-panel-egress"
        role="tabpanel"
        aria-labelledby="advanced-tab-egress"
        hidden={tab !== "egress"}
      >
        <EgressSettingsForm
          key={egress.data.revision}
          setting={egress.data}
          onDirtyChange={reportEgressDirty}
        />
      </div>

      <div
        id="advanced-panel-snapshot"
        role="tabpanel"
        aria-labelledby="advanced-tab-snapshot"
        hidden={tab !== "snapshot"}
      >
        <SnapshotSettingsForm
          key={snapshot.data.revision}
          setting={snapshot.data}
          onDirtyChange={reportSnapshotDirty}
        />
      </div>

      <div
        id="advanced-panel-captcha"
        role="tabpanel"
        aria-labelledby="advanced-tab-captcha"
        hidden={tab !== "captcha"}
      >
        <CaptchaSettingsForm
          key={captcha.data.revision}
          setting={captcha.data}
          onDirtyChange={reportCaptchaDirty}
        />
      </div>

      <UnsavedChangesDialog blocker={blocked} />
    </div>
  );
}

interface EgressFormProps {
  setting: SettingWithValue<"setting.egress">;
  onDirtyChange: (dirty: boolean) => void;
}

function EgressSettingsForm({ setting, onDirtyChange }: EgressFormProps) {
  const { t } = useTranslation();
  const save = useAdminSettingSave("setting.egress");
  const reconcile = useAdminSettingReconcile("setting.egress");
  const passwordStored = setting.secretSet?.password === true;
  const [willClearSecret, setWillClearSecret] = useState(false);
  const [formError, setFormError] = useState("");
  const schema = useMemo(() => createEgressSettingsSchema(t), [t]);

  const modeOptions = [
    { value: "inherit", label: t("admin.advanced.egress.mode.inherit") },
    { value: "direct", label: t("admin.advanced.egress.mode.direct") },
    { value: "proxy", label: t("admin.advanced.egress.mode.proxy") },
  ];

  const form = useForm<EgressSettings>({
    resolver: zodResolver(schema),
    defaultValues: { ...setting.value, password: "" },
    mode: "onSubmit",
  });

  const mode = useWatch({ control: form.control, name: "mode" });
  const isProxy = mode === "proxy";
  const dirty = form.formState.isDirty || willClearSecret;
  const errors = form.formState.errors;

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    const patch = changedFields(
      values,
      form.formState.dirtyFields as Partial<Record<keyof EgressSettings, unknown>>,
    );
    // An empty value means "keep the stored password"; only the clear action erases it.
    if (!patch.password) delete patch.password;

    const clearSecrets = willClearSecret ? ["password"] : undefined;
    if (Object.keys(patch).length === 0 && !clearSecrets) return;

    try {
      await save.mutateAsync({ patch, clearSecrets });
    } catch (error) {
      const violations = fieldErrorsOf(error);
      if (violations.length === 0) {
        toast.error(t("error.title"), t(errorMessageKey(error)));
        setFormError(t("admin.advanced.saveFailed"));
        return;
      }

      let unmatched = false;
      for (const { field, message } of violations) {
        if (field in values) {
          form.setError(field as FieldPath<EgressSettings>, { type: "server", message });
        } else {
          unmatched = true;
        }
      }
      if (unmatched) setFormError(t("admin.advanced.saveFailed"));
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
        pending={save.isPending}
        onDiscard={() => {
          form.reset(setting.value);
          setWillClearSecret(false);
          setFormError("");
        }}
      />

      <SettingsGroup>
        <SettingsList>
          <SettingsRow
            label={t("admin.advanced.egress.mode.label")}
            description={t("admin.advanced.egress.mode.description")}
            htmlFor="egress-mode"
          >
            <Field invalid={Boolean(errors.mode)}>
              <Controller
                control={form.control}
                name="mode"
                render={({ field }) => (
                  <Select
                    id="egress-mode"
                    value={field.value}
                    options={modeOptions}
                    onValueChange={(next) => {
                      field.onChange(next);
                      if (next !== "proxy") {
                        form.clearErrors(["url", "username", "password"]);
                        setWillClearSecret(false);
                      }
                    }}
                  />
                )}
              />
              <FieldError>{errors.mode?.message}</FieldError>
            </Field>
          </SettingsRow>

          {isProxy ? (
            <>
              <SettingsRow
                label={t("admin.advanced.egress.url.label")}
                description={t("admin.advanced.egress.url.description")}
                htmlFor="egress-url"
              >
                <Field invalid={Boolean(errors.url)}>
                  <Input
                    id="egress-url"
                    type="url"
                    inputMode="url"
                    autoComplete="off"
                    spellCheck={false}
                    placeholder={t("admin.advanced.egress.url.placeholder")}
                    aria-invalid={Boolean(errors.url) || undefined}
                    {...form.register("url")}
                  />
                  <FieldError>{errors.url?.message}</FieldError>
                </Field>
              </SettingsRow>

              <SettingsRow
                label={t("admin.advanced.egress.username.label")}
                description={t("admin.advanced.egress.username.description")}
                htmlFor="egress-username"
              >
                <Field invalid={Boolean(errors.username)}>
                  <Input
                    id="egress-username"
                    autoComplete="off"
                    spellCheck={false}
                    aria-invalid={Boolean(errors.username) || undefined}
                    {...form.register("username")}
                  />
                  <FieldError>{errors.username?.message}</FieldError>
                </Field>
              </SettingsRow>

              <SettingsRow
                label={t("admin.advanced.egress.password.label")}
                description={t("admin.advanced.egress.password.description")}
                htmlFor="egress-password"
              >
                <Field invalid={Boolean(errors.password)}>
                  <Input
                    id="egress-password"
                    type="password"
                    autoComplete="new-password"
                    aria-invalid={Boolean(errors.password) || undefined}
                    placeholder={
                      passwordStored && !willClearSecret
                        ? t("admin.advanced.egress.password.storedPlaceholder")
                        : undefined
                    }
                    {...form.register("password", {
                      onChange: () => setWillClearSecret(false),
                    })}
                  />
                  {passwordStored ? (
                    <div className="flex flex-col gap-2xs">
                      <div>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          onClick={() => setWillClearSecret((current) => !current)}
                        >
                          {willClearSecret
                            ? t("admin.advanced.egress.password.keep")
                            : t("admin.advanced.egress.password.clear")}
                        </Button>
                      </div>
                      {willClearSecret ? (
                        <p className="text-xs leading-relaxed text-muted">
                          {t("admin.advanced.egress.password.clearHint")}
                        </p>
                      ) : null}
                    </div>
                  ) : null}
                  <FieldError>{errors.password?.message}</FieldError>
                </Field>
              </SettingsRow>
            </>
          ) : null}

          {mode !== "direct" ? (
            <SettingsRow
              label={t("admin.advanced.egress.noProxy.label")}
              description={t("admin.advanced.egress.noProxy.description")}
              htmlFor="egress-noProxy"
            >
              <Field invalid={Boolean(errors.noProxy)}>
                <Controller
                  control={form.control}
                  name="noProxy"
                  render={({ field }) => (
                    <TagsInput
                      id="egress-noProxy"
                      values={field.value
                        .split(",")
                        .map((value) => value.trim())
                        .filter(Boolean)}
                      onValuesChange={(values) => field.onChange(values.join(", "))}
                      suggestions={["localhost", "127.0.0.1", "::1", ".local"]}
                      placeholder={t("admin.advanced.egress.noProxy.placeholder")}
                      removeLabel={(value) => t("admin.settings.tags.remove", { value })}
                    />
                  )}
                />
                <FieldError>{errors.noProxy?.message}</FieldError>
              </Field>
            </SettingsRow>
          ) : null}

          {isProxy ? (
            <SettingsRow
              label={t("admin.advanced.egress.bypassPrivate.label")}
              description={t("admin.advanced.egress.bypassPrivate.description")}
              htmlFor="egress-bypassPrivate"
            >
              <Controller
                control={form.control}
                name="bypassPrivate"
                render={({ field }) => (
                  <Switch
                    id="egress-bypassPrivate"
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                )}
              />
            </SettingsRow>
          ) : null}
        </SettingsList>
      </SettingsGroup>
    </form>
  );
}

interface SnapshotFormProps {
  setting: SettingWithValue<"setting.backup">;
  onDirtyChange: (dirty: boolean) => void;
}

function SnapshotSettingsForm({ setting, onDirtyChange }: SnapshotFormProps) {
  const { t } = useTranslation();
  const save = useAdminSettingSave("setting.backup");
  const reconcile = useAdminSettingReconcile("setting.backup");
  const [formError, setFormError] = useState("");
  const schema = useMemo(() => createSnapshotSettingsSchema(t), [t]);

  const form = useForm<SnapshotFormValues>({
    resolver: zodResolver(schema),
    defaultValues: { enabled: setting.value.enabled, cron: setting.value.cron },
    mode: "onSubmit",
  });

  const dirty = form.formState.isDirty;
  const errors = form.formState.errors;

  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    const patch = changedFields(
      values,
      form.formState.dirtyFields as Partial<Record<keyof SnapshotFormValues, unknown>>,
    );
    if (Object.keys(patch).length === 0) return;

    try {
      await save.mutateAsync({ patch });
    } catch (error) {
      const violations = fieldErrorsOf(error);
      if (violations.length === 0) {
        toast.error(t("error.title"), t(errorMessageKey(error)));
        setFormError(t("admin.advanced.saveFailed"));
        return;
      }

      let unmatched = false;
      for (const { field, message } of violations) {
        if (field in values) {
          form.setError(field as FieldPath<SnapshotFormValues>, { type: "server", message });
        } else {
          unmatched = true;
        }
      }
      if (unmatched) setFormError(t("admin.advanced.saveFailed"));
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
        pending={save.isPending}
        onDiscard={() => {
          form.reset({ enabled: setting.value.enabled, cron: setting.value.cron });
          setFormError("");
        }}
      />

      <SettingsGroup>
        <SettingsList>
          <SettingsRow
            label={t("admin.advanced.snapshot.enabled.label")}
            description={t("admin.advanced.snapshot.enabled.description")}
            htmlFor="snapshot-enabled"
          >
            <Controller
              control={form.control}
              name="enabled"
              render={({ field }) => (
                <Switch
                  id="snapshot-enabled"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.advanced.snapshot.cron.label")}
            description={t("admin.advanced.snapshot.cron.description")}
          >
            <Field invalid={Boolean(errors.cron)}>
              <Controller
                control={form.control}
                name="cron"
                render={({ field }) => (
                  <ScheduleField
                    id="snapshot-cron"
                    value={field.value}
                    onChange={field.onChange}
                    aria-invalid={Boolean(errors.cron) || undefined}
                  />
                )}
              />
              <FieldError>{errors.cron?.message}</FieldError>
            </Field>
          </SettingsRow>
        </SettingsList>
      </SettingsGroup>
    </form>
  );
}

/* ----------------------------------------------------------------- Captcha */

type CaptchaErrorKey =
  | "admin.advanced.captcha.errors.number"
  | "admin.advanced.captcha.errors.difficulty";

function createCaptchaSchema(t: (key: CaptchaErrorKey) => string) {
  return z.object({
    enabled: z.boolean(),
    protectLogin: z.boolean(),
    protectRegister: z.boolean(),
    protectComment: z.boolean(),
    difficulty: z
      .number(t("admin.advanced.captcha.errors.number"))
      .int(t("admin.advanced.captcha.errors.difficulty"))
      .min(2, t("admin.advanced.captcha.errors.difficulty"))
      .max(6, t("admin.advanced.captcha.errors.difficulty")),
  }) satisfies z.ZodType<CaptchaSettings>;
}

interface CaptchaFormProps {
  setting: SettingWithValue<"setting.auth.captcha">;
  onDirtyChange: (dirty: boolean) => void;
}

function CaptchaSettingsForm({ setting, onDirtyChange }: CaptchaFormProps) {
  const { t } = useTranslation();
  const save = useAdminSettingSave("setting.auth.captcha");
  const reconcile = useAdminSettingReconcile("setting.auth.captcha");
  const [formError, setFormError] = useState("");
  const schema = useMemo(() => createCaptchaSchema(t), [t]);

  const form = useForm<CaptchaSettings>({
    resolver: zodResolver(schema),
    defaultValues: setting.value,
    mode: "onSubmit",
  });

  const enabled = useWatch({ control: form.control, name: "enabled" });
  const dirty = form.formState.isDirty;
  useEffect(() => {
    onDirtyChange(dirty);
  }, [dirty, onDirtyChange]);
  const errors = form.formState.errors;

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    const patch = changedFields(
      values,
      form.formState.dirtyFields as Partial<Record<keyof CaptchaSettings, unknown>>,
    );
    if (Object.keys(patch).length === 0) return;

    try {
      await save.mutateAsync({ patch });
    } catch (error) {
      const violations = fieldErrorsOf(error);
      if (violations.length === 0) {
        toast.error(t("error.title"), t(errorMessageKey(error)));
        setFormError(t("admin.advanced.saveFailed"));
        return;
      }

      let unmatched = false;
      for (const { field, message } of violations) {
        if (field in values) {
          form.setError(field as FieldPath<CaptchaSettings>, { type: "server", message });
        } else {
          unmatched = true;
        }
      }
      if (unmatched) setFormError(t("admin.advanced.saveFailed"));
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
        pending={save.isPending}
        onDiscard={() => {
          form.reset(setting.value);
          setFormError("");
        }}
      />

      <SettingsGroup>
        <SettingsList>
          <SettingsRow
            label={t("admin.advanced.captcha.enabled.label")}
            description={t("admin.advanced.captcha.enabled.description")}
            htmlFor="captcha-enabled"
          >
            <Controller
              control={form.control}
              name="enabled"
              render={({ field }) => (
                <Switch
                  id="captcha-enabled"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.advanced.captcha.protectLogin.label")}
            description={t("admin.advanced.captcha.protectLogin.description")}
            htmlFor="captcha-protectLogin"
          >
            <Controller
              control={form.control}
              name="protectLogin"
              render={({ field }) => (
                <Switch
                  id="captcha-protectLogin"
                  checked={field.value}
                  disabled={!enabled}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.advanced.captcha.protectRegister.label")}
            description={t("admin.advanced.captcha.protectRegister.description")}
            htmlFor="captcha-protectRegister"
          >
            <Controller
              control={form.control}
              name="protectRegister"
              render={({ field }) => (
                <Switch
                  id="captcha-protectRegister"
                  checked={field.value}
                  disabled={!enabled}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.advanced.captcha.protectComment.label")}
            description={t("admin.advanced.captcha.protectComment.description")}
            htmlFor="captcha-protectComment"
          >
            <Controller
              control={form.control}
              name="protectComment"
              render={({ field }) => (
                <Switch
                  id="captcha-protectComment"
                  checked={field.value}
                  disabled={!enabled}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.advanced.captcha.difficulty.label")}
            description={t("admin.advanced.captcha.difficulty.description")}
          >
            <Field invalid={Boolean(errors.difficulty)}>
              <Controller
                control={form.control}
                name="difficulty"
                render={({ field }) => (
                  <Slider
                    value={field.value}
                    onValueChange={field.onChange}
                    min={2}
                    max={6}
                    step={1}
                    showValue
                    ticks={["2", "3", "4", "5", "6"]}
                    aria-label={t("admin.advanced.captcha.difficulty.label")}
                  />
                )}
              />
              <FieldError>{errors.difficulty?.message}</FieldError>
            </Field>
          </SettingsRow>
        </SettingsList>
      </SettingsGroup>
    </form>
  );
}
