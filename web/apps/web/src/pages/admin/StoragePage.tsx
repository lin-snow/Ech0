import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery, type UseQueryResult } from "@tanstack/react-query";
import { Button } from "@ech0/ui/button";
import { cn } from "@ech0/ui/cn";
import { Combobox } from "@ech0/ui/combobox";
import { Field, FieldError } from "@ech0/ui/field";
import { Input } from "@ech0/ui/input";
import { SegmentedControl } from "@ech0/ui/segmented-control";
import { Switch } from "@ech0/ui/switch";
import { HardDrive } from "lucide-react";
import { useMemo, useState, type FormEvent } from "react";
import { Controller, useForm, type FieldPath } from "react-hook-form";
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
import {
  s3SettingQuery,
  storageMountsQuery,
  storageSettingQuery,
  useAdminSettingReconcile,
  useAdminSettingSave,
} from "@/features/adminStorage/api";
import { changedFields, isHttpUrl } from "@/features/settings/model";
import { toast } from "@/lib/toast";
import type { S3Settings, SettingWithValue, StorageMount, StorageSettings } from "@ech0/api-client";

type StorageTab = "backend" | "mounts";

/** Common regions stay suggestions: self-hosted endpoints may use any name. */
const REGION_SUGGESTIONS = [
  "us-east-1",
  "us-west-2",
  "eu-west-1",
  "eu-central-1",
  "ap-southeast-1",
  "ap-northeast-1",
  "auto",
] as const;

type StorageErrorKey =
  | "admin.storage.errors.endpointRequired"
  | "admin.storage.errors.endpointInvalid"
  | "admin.storage.errors.bucketRequired"
  | "admin.storage.errors.accessKeyRequired"
  | "admin.storage.errors.secretKeyRequired";

type Translate = (key: StorageErrorKey) => string;

/**
 * Mirror the server rule set: while storage is enabled the endpoint must be an
 * absolute http(s) URL, the bucket and access key are required, and a secret
 * must exist either in the form or already on the server.
 */
function createStorageSettingsSchema(t: Translate, secretStored: boolean) {
  return z
    .object({
      enabled: z.boolean(),
      endpoint: z.string(),
      region: z.string(),
      bucket: z.string(),
      accessKey: z.string(),
      secretKey: z.string(),
      useSsl: z.boolean(),
      forcePathStyle: z.boolean(),
    })
    .superRefine((value, ctx) => {
      if (!value.enabled) return;

      const endpoint = value.endpoint.trim();
      if (endpoint === "") {
        ctx.addIssue({
          code: "custom",
          path: ["endpoint"],
          message: t("admin.storage.errors.endpointRequired"),
        });
      } else if (!isHttpUrl(endpoint)) {
        ctx.addIssue({
          code: "custom",
          path: ["endpoint"],
          message: t("admin.storage.errors.endpointInvalid"),
        });
      }

      if (value.bucket.trim() === "") {
        ctx.addIssue({
          code: "custom",
          path: ["bucket"],
          message: t("admin.storage.errors.bucketRequired"),
        });
      }

      if (value.accessKey.trim() === "") {
        ctx.addIssue({
          code: "custom",
          path: ["accessKey"],
          message: t("admin.storage.errors.accessKeyRequired"),
        });
      }

      if (!secretStored && value.secretKey.trim() === "") {
        ctx.addIssue({
          code: "custom",
          path: ["secretKey"],
          message: t("admin.storage.errors.secretKeyRequired"),
        });
      }
    }) satisfies z.ZodType<S3Settings>;
}

const SIZE_UNITS = ["B", "KB", "MB", "GB", "TB", "PB"] as const;

function formatBytes(bytes: number): string {
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < SIZE_UNITS.length - 1) {
    value /= 1024;
    unit += 1;
  }
  const formatted = new Intl.NumberFormat(undefined, {
    maximumFractionDigits: value >= 10 ? 0 : 1,
  }).format(value);
  return `${formatted} ${SIZE_UNITS[unit] ?? "B"}`;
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

/** S3 backend, the default upload target and the mounts the server exposes. */
export function StoragePage() {
  const { t } = useTranslation();
  const s3 = useQuery(s3SettingQuery);
  const storage = useQuery(storageSettingQuery);
  const mounts = useQuery(storageMountsQuery);
  const reconcile = useAdminSettingReconcile("setting.s3");
  const [tab, setTab] = useState<StorageTab>("backend");

  const tabs = [
    { value: "backend" as const, label: t("admin.storage.tabs.backend") },
    { value: "mounts" as const, label: t("admin.storage.tabs.mounts") },
  ];

  if (s3.isPending) return <EmptyState label={t("common.loading")} />;
  if (s3.isError) {
    return (
      <QueryError error={s3.error} retrying={s3.isFetching} onRetry={() => void s3.refetch()} />
    );
  }

  return (
    <div className="flex flex-col gap-lg">
      <ApplyStatus
        status={s3.data.status}
        applyError={s3.data.applyError}
        retrying={reconcile.isPending}
        onRetry={() => reconcile.mutate()}
      />

      <SegmentedTabs
        idPrefix="storage"
        label={t("admin.storage.title")}
        options={tabs}
        value={tab}
        onValueChange={setTab}
      />

      <div
        id="storage-panel-backend"
        role="tabpanel"
        aria-labelledby="storage-tab-backend"
        hidden={tab !== "backend"}
      >
        <StorageBackendForm key={s3.data.revision} setting={s3.data} />
      </div>

      <div
        id="storage-panel-mounts"
        role="tabpanel"
        aria-labelledby="storage-tab-mounts"
        hidden={tab !== "mounts"}
      >
        <MountedStorage mounts={mounts} setting={storage} s3Enabled={s3.data.value.enabled} />
      </div>
    </div>
  );
}

interface StorageBackendFormProps {
  setting: SettingWithValue<"setting.s3">;
}

function StorageBackendForm({ setting }: StorageBackendFormProps) {
  const { t } = useTranslation();
  const save = useAdminSettingSave("setting.s3");
  const secretStored = setting.secretSet?.secretKey === true;
  const [willClearSecret, setWillClearSecret] = useState(false);
  const [formError, setFormError] = useState("");
  const schema = useMemo(() => createStorageSettingsSchema(t, secretStored), [t, secretStored]);

  const form = useForm<S3Settings>({
    resolver: zodResolver(schema),
    defaultValues: { ...setting.value, secretKey: "" },
    mode: "onSubmit",
  });

  const dirty = form.formState.isDirty || willClearSecret;
  const blocker = useUnsavedChanges(dirty);

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    const patch = changedFields(
      values,
      form.formState.dirtyFields as Partial<Record<keyof S3Settings, unknown>>,
    );
    // An empty value means "keep the stored secret"; only the clear action erases it.
    if (!patch.secretKey) delete patch.secretKey;

    const clearSecrets = willClearSecret ? ["secretKey"] : undefined;
    if (Object.keys(patch).length === 0 && !clearSecrets) return;

    try {
      await save.mutateAsync({ patch, clearSecrets });
    } catch (error) {
      const violations = fieldErrorsOf(error);
      if (violations.length === 0) {
        toast.error(t("error.title"), t(errorMessageKey(error)));
        setFormError(t("admin.storage.saveFailed"));
        return;
      }

      let unmatched = false;
      for (const { field, message } of violations) {
        if (field in values) {
          form.setError(field as FieldPath<S3Settings>, { type: "server", message });
        } else {
          unmatched = true;
        }
      }
      if (unmatched) setFormError(t("admin.storage.saveFailed"));
    }
  });

  return (
    <form onSubmit={onSubmit} noValidate className="flex flex-col gap-md">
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
            label={t("admin.storage.backend.enabled.label")}
            description={t("admin.storage.backend.enabled.description")}
            htmlFor="storage-enabled"
          >
            <Controller
              control={form.control}
              name="enabled"
              render={({ field }) => (
                <Switch
                  id="storage-enabled"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.storage.backend.endpoint.label")}
            description={t("admin.storage.backend.endpoint.description")}
            htmlFor="storage-endpoint"
          >
            <Field invalid={Boolean(form.formState.errors.endpoint?.message)}>
              <Input
                id="storage-endpoint"
                type="url"
                inputMode="url"
                autoComplete="url"
                aria-invalid={Boolean(form.formState.errors.endpoint?.message) || undefined}
                placeholder={t("admin.storage.backend.endpoint.placeholder")}
                {...form.register("endpoint")}
              />
              {form.formState.errors.endpoint?.message ? (
                <FieldError match>{form.formState.errors.endpoint.message}</FieldError>
              ) : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.storage.backend.region.label")}
            description={t("admin.storage.backend.region.description")}
            htmlFor="storage-region"
          >
            <Controller
              control={form.control}
              name="region"
              render={({ field }) => (
                <Combobox
                  id="storage-region"
                  value={field.value}
                  onValueChange={field.onChange}
                  options={REGION_SUGGESTIONS}
                  placeholder={t("admin.storage.backend.region.placeholder")}
                  emptyLabel={t("admin.settings.combobox.empty")}
                  clearLabel={t("admin.settings.combobox.clear")}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.storage.backend.bucket.label")}
            description={t("admin.storage.backend.bucket.description")}
            htmlFor="storage-bucket"
          >
            <Field invalid={Boolean(form.formState.errors.bucket?.message)}>
              <Input
                id="storage-bucket"
                autoComplete="off"
                aria-invalid={Boolean(form.formState.errors.bucket?.message) || undefined}
                {...form.register("bucket")}
              />
              {form.formState.errors.bucket?.message ? (
                <FieldError match>{form.formState.errors.bucket.message}</FieldError>
              ) : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.storage.backend.accessKey.label")}
            description={t("admin.storage.backend.accessKey.description")}
            htmlFor="storage-accessKey"
          >
            <Field invalid={Boolean(form.formState.errors.accessKey?.message)}>
              <Input
                id="storage-accessKey"
                autoComplete="off"
                spellCheck={false}
                aria-invalid={Boolean(form.formState.errors.accessKey?.message) || undefined}
                {...form.register("accessKey")}
              />
              {form.formState.errors.accessKey?.message ? (
                <FieldError match>{form.formState.errors.accessKey.message}</FieldError>
              ) : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.storage.backend.secretKey.label")}
            description={t("admin.storage.backend.secretKey.description")}
            htmlFor="storage-secretKey"
            orientation="stacked"
          >
            <Field invalid={Boolean(form.formState.errors.secretKey?.message)}>
              <Controller
                control={form.control}
                name="secretKey"
                render={({ field }) => (
                  <SecretField
                    id="storage-secretKey"
                    aria-invalid={Boolean(form.formState.errors.secretKey?.message) || undefined}
                    value={field.value}
                    onChange={field.onChange}
                    stored={secretStored}
                    clearing={willClearSecret}
                    onClearingChange={setWillClearSecret}
                    placeholder={t("admin.storage.backend.secretKey.storedPlaceholder")}
                    storedLabel={t("admin.storage.backend.secretKey.storedPlaceholder")}
                    clearLabel={t("admin.storage.backend.secretKey.clear")}
                    keepLabel={t("admin.storage.backend.secretKey.keep")}
                    clearedLabel={t("admin.storage.backend.secretKey.clearHint")}
                    showLabel={t("admin.settings.secret.show")}
                    hideLabel={t("admin.settings.secret.hide")}
                  />
                )}
              />
              {form.formState.errors.secretKey?.message ? (
                <FieldError match>{form.formState.errors.secretKey.message}</FieldError>
              ) : null}
            </Field>
          </SettingsRow>

          <SettingsRow
            label={t("admin.storage.backend.useSsl.label")}
            description={t("admin.storage.backend.useSsl.description")}
            htmlFor="storage-useSsl"
          >
            <Controller
              control={form.control}
              name="useSsl"
              render={({ field }) => (
                <Switch
                  id="storage-useSsl"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>

          <SettingsRow
            label={t("admin.storage.backend.forcePathStyle.label")}
            description={t("admin.storage.backend.forcePathStyle.description")}
            htmlFor="storage-forcePathStyle"
          >
            <Controller
              control={form.control}
              name="forcePathStyle"
              render={({ field }) => (
                <Switch
                  id="storage-forcePathStyle"
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              )}
            />
          </SettingsRow>
        </SettingsList>
      </SettingsGroup>

      <UnsavedChangesDialog blocker={blocker} />
    </form>
  );
}

interface DefaultStorageFormProps {
  setting: SettingWithValue<"setting.storage">;
  /** S3 can only be the default once its backend group is enabled. */
  s3Enabled: boolean;
}

/**
 * The target an upload uses when the request names no storage. Without S3 the
 * instance has exactly one backend left, so the control degrades to local.
 */
function DefaultStorageForm({ setting, s3Enabled }: DefaultStorageFormProps) {
  const { t } = useTranslation();
  const save = useAdminSettingSave("setting.storage");
  const reconcile = useAdminSettingReconcile("setting.storage");
  const [value, setValue] = useState<StorageSettings["default"]>(setting.value.default);
  const [formError, setFormError] = useState("");

  const dirty = value !== setting.value.default;

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setFormError("");
    if (!dirty) return;

    try {
      await save.mutateAsync({ patch: { default: value } });
    } catch (error) {
      toast.error(t("error.title"), t(errorMessageKey(error)));
      setFormError(t("admin.storage.saveFailed"));
    }
  };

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
          setValue(setting.value.default);
          setFormError("");
        }}
      />

      <SettingsGroup>
        <SettingsList>
          <SettingsRow
            label={t("admin.storage.defaultTarget.label")}
            description={t("admin.storage.defaultTarget.description")}
          >
            <div className="flex flex-col gap-sm">
              <SegmentedControl
                value={value}
                onValueChange={(next) => setValue(next === "s3" ? "s3" : "local")}
                options={[
                  { value: "local", label: t("admin.storage.defaultTarget.local") },
                  {
                    value: "s3",
                    label: t("admin.storage.defaultTarget.s3"),
                    disabled: !s3Enabled,
                  },
                ]}
                aria-label={t("admin.storage.defaultTarget.label")}
              />
              {s3Enabled ? null : (
                <p className="text-xs leading-relaxed text-muted">
                  {t("admin.storage.defaultTarget.noS3")}
                </p>
              )}
            </div>
          </SettingsRow>
        </SettingsList>
      </SettingsGroup>
    </form>
  );
}

interface MountedStorageProps {
  mounts: UseQueryResult<StorageMount[]>;
  setting: UseQueryResult<SettingWithValue<"setting.storage">>;
  s3Enabled: boolean;
}

function MountedStorage({ mounts, setting, s3Enabled }: MountedStorageProps) {
  const { t } = useTranslation();

  return (
    <div className="flex flex-col gap-lg">
      {setting.isPending ? (
        <EmptyState label={t("common.loading")} />
      ) : setting.isError ? (
        <QueryError
          error={setting.error}
          retrying={setting.isFetching}
          onRetry={() => void setting.refetch()}
        />
      ) : (
        <DefaultStorageForm
          key={setting.data.revision}
          setting={setting.data}
          s3Enabled={s3Enabled}
        />
      )}

      <div className="flex flex-col gap-sm">
        <p className="text-xs leading-relaxed text-muted">
          {t("admin.storage.mounts.availability")}
        </p>

        {mounts.isPending ? (
          <EmptyState label={t("common.loading")} />
        ) : mounts.isError ? (
          <QueryError
            error={mounts.error}
            retrying={mounts.isFetching}
            onRetry={() => void mounts.refetch()}
          />
        ) : mounts.data.length === 0 ? (
          <EmptyState label={t("admin.storage.mounts.empty")} />
        ) : (
          <ul className="grid grid-cols-2 gap-sm lg:grid-cols-3">
            {mounts.data.map((mount, index) => (
              <MountedDrive key={mount.id} mount={mount} index={index} />
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

/**
 * One backend as a small drive: a label strip with type and bay number, the
 * drive face with its capacity, and a status row. Flat borders only; the
 * compact rectangle is the metaphor.
 */
function MountedDrive({ mount, index }: { mount: StorageMount; index: number }) {
  const { t } = useTranslation();
  const label = mount.label.trim() || mount.type;
  const maxSize =
    mount.maxObjectSize > 0
      ? formatBytes(mount.maxObjectSize)
      : t("admin.storage.mounts.unlimited");
  const statusTone = mount.ready ? "text-success" : "text-danger";
  const statusDot = mount.ready ? "bg-success" : "bg-danger";

  return (
    <li className="min-w-0">
      <article className="overflow-hidden border border-line bg-surface transition-colors motion-reduce:transition-none hover:border-line-strong">
        <div className="flex h-6 items-center justify-between border-b border-line bg-soft/60 px-sm">
          <span className="font-mono text-xs tracking-title text-muted uppercase">
            {mount.type}
          </span>
          <span className="font-mono text-xs tracking-ui text-muted">
            {String(index + 1).padStart(2, "0")}
          </span>
        </div>

        <div className="px-sm py-sm">
          <div className="flex items-center gap-xs">
            <HardDrive
              aria-hidden="true"
              className="shrink-0 text-ink-2"
              size={14}
              strokeWidth={1.7}
            />
            <p className="truncate text-[13px] font-medium tracking-ui text-ink">{label}</p>
          </div>

          <p className="mt-2xs truncate text-xs leading-none text-muted">
            {t("admin.storage.mounts.maxObjectSize", { size: maxSize })}
          </p>

          <div className="mt-xs flex items-center justify-between gap-xs text-xs leading-none">
            <span className={cn("inline-flex shrink-0 items-center gap-xs", statusTone)}>
              <span aria-hidden="true" className={cn("size-1.5 rounded-pill", statusDot)} />
              {mount.ready ? t("admin.storage.mounts.ready") : t("admin.storage.mounts.notReady")}
            </span>
            <span className="truncate text-muted">
              {mount.enabled
                ? t("admin.storage.mounts.enabled")
                : t("admin.storage.mounts.disabled")}
            </span>
          </div>
        </div>
      </article>
    </li>
  );
}
