import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Button } from "@ech0/ui/button";
import { Field, FieldError } from "@ech0/ui/field";
import { Input } from "@ech0/ui/input";
import { Select } from "@ech0/ui/select";
import { Switch } from "@ech0/ui/switch";
import { useMemo, useRef, useState } from "react";
import { Controller, useForm, useWatch, type FieldPath } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { SegmentedTabs } from "@/app/layouts/SegmentedTabs";
import { errorMessageKey, fieldErrorsOf } from "@/api/errors";
import {
  ApplyStatus,
  SettingsGroup,
  SettingsList,
  SettingsRow,
  SettingsSaveBar,
} from "@/components/admin/Settings";
import { LongTextField } from "@/components/admin/LongTextField";
import { UnsavedChangesDialog } from "@/components/admin/UnsavedChanges";
import { useUnsavedChanges } from "@/components/admin/useUnsavedChanges";
import { EmptyState } from "@/components/ui/Page";
import { settingQuery, useReconcileSetting, useUpdateSetting } from "@/features/settings/api";
import { changedFields, createSystemSettingsSchema } from "@/features/settings/model";
import {
  exceedsStorageLimit,
  pickUploadStorage,
  storageKindLabel,
  uploadStoragesQuery,
} from "@/features/uploads/api";
import { formatBytes } from "@/lib/date";
import { LOCALE_ENDONYMS, SUPPORTED_LOCALES } from "@/lib/i18n/locales";
import { toast } from "@/lib/toast";
import type { SettingWithValue, SystemSettings } from "@ech0/api-client";

const LOCALE_OPTIONS = SUPPORTED_LOCALES.map((locale) => ({
  value: locale,
  label: LOCALE_ENDONYMS[locale],
}));

type GeneralTab = "basic" | "appearance" | "custom";

/** Which tab owns each field; server errors switch to the hiding tab. */
const FIELD_TAB: Record<keyof SystemSettings, GeneralTab> = {
  siteTitle: "basic",
  serverName: "basic",
  serverUrl: "basic",
  locale: "basic",
  allowRegister: "basic",
  logoFileId: "appearance",
  footer: "appearance",
  icp: "appearance",
  privacyPolicy: "appearance",
  showPrivacyFooter: "appearance",
  metingApi: "custom",
  customCss: "custom",
  customJs: "custom",
};

/**
 * General settings are one group: the form stages edits locally and merges
 * only the dirty fields on save. A revision change remounts the form, so the
 * fields always reflect what the server actually stored.
 */
export function GeneralPage() {
  const { t } = useTranslation();
  const query = useQuery(settingQuery("setting.system"));

  if (query.isPending) return <EmptyState label={t("common.loading")} />;
  if (query.isError) {
    return (
      <div className="flex flex-col items-center gap-sm py-10">
        <p role="alert" className="text-sm text-danger">
          {t(errorMessageKey(query.error))}
        </p>
        <Button variant="outline" size="sm" onClick={() => void query.refetch()}>
          {t("error.retry")}
        </Button>
      </div>
    );
  }

  return <SystemSettingsForm key={query.data.revision} setting={query.data} />;
}

interface SystemSettingsFormProps {
  setting: SettingWithValue<"setting.system">;
}

function SystemSettingsForm({ setting }: SystemSettingsFormProps) {
  const { t } = useTranslation();
  const update = useUpdateSetting("setting.system");
  const reconcile = useReconcileSetting("setting.system");
  const schema = useMemo(() => createSystemSettingsSchema(t), [t]);
  const [formError, setFormError] = useState("");
  const [tab, setTab] = useState<GeneralTab>("basic");
  const logoInput = useRef<HTMLInputElement>(null);
  const tabs = [
    { value: "basic" as const, label: t("admin.general.groups.basic.title") },
    { value: "appearance" as const, label: t("admin.general.groups.appearance.title") },
    { value: "custom" as const, label: t("admin.general.groups.custom.title") },
  ];

  const form = useForm<SystemSettings>({
    resolver: zodResolver(schema),
    defaultValues: setting.value,
    mode: "onSubmit",
  });

  const logoFileId = useWatch({ control: form.control, name: "logoFileId" });
  const dirty = form.formState.isDirty;
  const blocker = useUnsavedChanges(dirty);
  const longTextSummary = (lines: number, characters: number) =>
    t(lines === 1 ? "admin.settings.editor.summaryOne" : "admin.settings.editor.summary", {
      lines,
      characters,
    });

  // Instance assets are pinned to BlobFS when that mount is available; the
  // server still requires an explicit storage id for every managed write.
  const storages = useQuery(uploadStoragesQuery);
  const logoStorage = pickUploadStorage(storages.data?.storages ?? [], "blob");

  const uploadLogo = useMutation({
    mutationFn: async (file: File) => {
      if (!logoStorage) throw new Error(t("uploads.noStorage"));
      const [uploaded] = await api.files.upload([file], { storageId: logoStorage.id });
      return uploaded;
    },
    onSuccess: (file) => {
      if (!file) return;
      form.setValue("logoFileId", file.id, { shouldDirty: true, shouldValidate: true });
      toast.success(t("admin.general.logo.uploaded"));
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });

  const uploadLogoFile = (file: File) => {
    if (!logoStorage) {
      toast.error(t("error.title"), t("uploads.noStorage"));
      return;
    }
    if (exceedsStorageLimit(logoStorage, file.size)) {
      toast.error(
        t("error.title"),
        t("uploads.exceedsLimit", {
          name: logoStorage.label || t(storageKindLabel(logoStorage.type)),
          size: formatBytes(logoStorage.maxObjectSize),
        }),
      );
      return;
    }
    uploadLogo.mutate(file);
  };

  const errors = form.formState.errors;

  const onSubmit = form.handleSubmit(async (values) => {
    setFormError("");
    const patch = changedFields(
      values,
      form.formState.dirtyFields as Partial<Record<keyof SystemSettings, unknown>>,
    );
    if (Object.keys(patch).length === 0) return;

    try {
      await update.mutateAsync({ patch });
    } catch (error) {
      const violations = fieldErrorsOf(error);
      let unmatched = violations.length === 0;
      let rejectedTab: GeneralTab | undefined;
      for (const { field, message } of violations) {
        if (field in values) {
          const fieldName = field as keyof SystemSettings;
          form.setError(field as FieldPath<SystemSettings>, { type: "server", message });
          rejectedTab ??= FIELD_TAB[fieldName];
        } else {
          unmatched = true;
        }
      }
      if (unmatched) setFormError(t("admin.general.saveFailed"));
      if (rejectedTab) setTab(rejectedTab);
    }
  });

  return (
    <form onSubmit={onSubmit} noValidate className="flex flex-col gap-lg">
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

      <SegmentedTabs
        idPrefix="general"
        label={t("admin.general.title")}
        options={tabs}
        value={tab}
        onValueChange={setTab}
      />

      <div
        id="general-panel-basic"
        role="tabpanel"
        aria-labelledby="general-tab-basic"
        hidden={tab !== "basic"}
      >
        <SettingsGroup>
          <SettingsList>
            <SettingsRow
              label={t("admin.general.fields.siteTitle.label")}
              description={t("admin.general.fields.siteTitle.description")}
              htmlFor="siteTitle"
            >
              <Field invalid={Boolean(errors.siteTitle)}>
                <Input
                  id="siteTitle"
                  autoComplete="off"
                  aria-invalid={Boolean(errors.siteTitle) || undefined}
                  {...form.register("siteTitle")}
                />
                <FieldError>{errors.siteTitle?.message}</FieldError>
              </Field>
            </SettingsRow>

            <SettingsRow
              label={t("admin.general.fields.serverName.label")}
              description={t("admin.general.fields.serverName.description")}
              htmlFor="serverName"
            >
              <Field invalid={Boolean(errors.serverName)}>
                <Input
                  id="serverName"
                  autoComplete="off"
                  aria-invalid={Boolean(errors.serverName) || undefined}
                  {...form.register("serverName")}
                />
                <FieldError>{errors.serverName?.message}</FieldError>
              </Field>
            </SettingsRow>

            <SettingsRow
              label={t("admin.general.fields.serverUrl.label")}
              description={t("admin.general.fields.serverUrl.description")}
              htmlFor="serverUrl"
            >
              <Field invalid={Boolean(errors.serverUrl)}>
                <Input
                  id="serverUrl"
                  type="url"
                  inputMode="url"
                  autoComplete="url"
                  placeholder="https://"
                  aria-invalid={Boolean(errors.serverUrl) || undefined}
                  {...form.register("serverUrl")}
                />
                <FieldError>{errors.serverUrl?.message}</FieldError>
              </Field>
            </SettingsRow>

            <SettingsRow
              label={t("admin.general.fields.locale.label")}
              description={t("admin.general.fields.locale.description")}
              htmlFor="locale"
            >
              <Controller
                control={form.control}
                name="locale"
                render={({ field }) => (
                  <Field invalid={Boolean(errors.locale)}>
                    <Select
                      id="locale"
                      value={field.value}
                      onValueChange={field.onChange}
                      options={LOCALE_OPTIONS}
                    />
                    <FieldError>{errors.locale?.message}</FieldError>
                  </Field>
                )}
              />
            </SettingsRow>

            <SettingsRow
              label={t("admin.general.fields.allowRegister.label")}
              description={t("admin.general.fields.allowRegister.description")}
              htmlFor="allowRegister"
            >
              <Controller
                control={form.control}
                name="allowRegister"
                render={({ field }) => (
                  <Switch
                    id="allowRegister"
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                )}
              />
            </SettingsRow>
          </SettingsList>
        </SettingsGroup>
      </div>

      <div
        id="general-panel-appearance"
        role="tabpanel"
        aria-labelledby="general-tab-appearance"
        hidden={tab !== "appearance"}
      >
        <SettingsGroup>
          <SettingsList>
            <SettingsRow
              label={t("admin.general.fields.logo.label")}
              description={t("admin.general.fields.logo.description")}
            >
              <div className="flex flex-wrap items-center gap-sm">
                {logoFileId ? (
                  <img
                    src={api.files.contentURL(logoFileId)}
                    alt=""
                    className="size-11 rounded-control border border-line object-cover"
                  />
                ) : (
                  <span className="flex size-11 items-center justify-center rounded-control border border-dashed border-line text-[0.6rem] leading-tight text-muted">
                    {t("admin.general.logo.empty")}
                  </span>
                )}
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={uploadLogo.isPending || storages.isPending}
                  onClick={() => logoInput.current?.click()}
                >
                  {uploadLogo.isPending
                    ? t("common.uploading")
                    : logoFileId
                      ? t("admin.general.logo.replace")
                      : t("admin.general.logo.upload")}
                </Button>
                <input
                  ref={logoInput}
                  type="file"
                  accept="image/*"
                  className="sr-only"
                  tabIndex={-1}
                  onChange={(event) => {
                    const file = event.target.files?.[0];
                    event.target.value = "";
                    if (file) uploadLogoFile(file);
                  }}
                />
                {logoFileId ? (
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() =>
                      form.setValue("logoFileId", "", { shouldDirty: true, shouldValidate: true })
                    }
                  >
                    {t("admin.general.logo.remove")}
                  </Button>
                ) : null}
              </div>
            </SettingsRow>

            <SettingsRow
              label={t("admin.general.fields.footer.label")}
              description={t("admin.general.fields.footer.description")}
              htmlFor="footer"
            >
              <Field invalid={Boolean(errors.footer)}>
                <Input
                  id="footer"
                  autoComplete="off"
                  aria-invalid={Boolean(errors.footer) || undefined}
                  {...form.register("footer")}
                />
                <FieldError>{errors.footer?.message}</FieldError>
              </Field>
            </SettingsRow>

            <SettingsRow
              label={t("admin.general.fields.icp.label")}
              description={t("admin.general.fields.icp.description")}
              htmlFor="icp"
            >
              <Field invalid={Boolean(errors.icp)}>
                <Input
                  id="icp"
                  autoComplete="off"
                  aria-invalid={Boolean(errors.icp) || undefined}
                  {...form.register("icp")}
                />
                <FieldError>{errors.icp?.message}</FieldError>
              </Field>
            </SettingsRow>

            <SettingsRow
              label={t("admin.general.fields.privacyPolicy.label")}
              description={t("admin.general.fields.privacyPolicy.description")}
            >
              <Field invalid={Boolean(errors.privacyPolicy)}>
                <Controller
                  control={form.control}
                  name="privacyPolicy"
                  render={({ field }) => (
                    <LongTextField
                      label={t("admin.general.fields.privacyPolicy.label")}
                      description={t("admin.general.fields.privacyPolicy.description")}
                      value={field.value}
                      onChange={field.onChange}
                      emptyLabel={t("admin.settings.editor.empty")}
                      editLabel={t("admin.settings.editor.edit")}
                      editAriaLabel={t("admin.settings.editor.editField", {
                        field: t("admin.general.fields.privacyPolicy.label"),
                      })}
                      doneLabel={t("admin.settings.editor.done")}
                      clearLabel={t("admin.settings.editor.clear")}
                      summaryLabel={longTextSummary}
                    />
                  )}
                />
                <FieldError>{errors.privacyPolicy?.message}</FieldError>
              </Field>
            </SettingsRow>

            <SettingsRow
              label={t("admin.general.fields.showPrivacyFooter.label")}
              description={t("admin.general.fields.showPrivacyFooter.description")}
              htmlFor="showPrivacyFooter"
            >
              <Controller
                control={form.control}
                name="showPrivacyFooter"
                render={({ field }) => (
                  <Switch
                    id="showPrivacyFooter"
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                )}
              />
            </SettingsRow>
          </SettingsList>
        </SettingsGroup>
      </div>

      <div
        id="general-panel-custom"
        role="tabpanel"
        aria-labelledby="general-tab-custom"
        hidden={tab !== "custom"}
      >
        <SettingsGroup>
          <SettingsList>
            <SettingsRow
              label={t("admin.general.fields.metingApi.label")}
              description={t("admin.general.fields.metingApi.description")}
              htmlFor="metingApi"
            >
              <Field invalid={Boolean(errors.metingApi)}>
                <Input
                  id="metingApi"
                  type="url"
                  inputMode="url"
                  aria-invalid={Boolean(errors.metingApi) || undefined}
                  {...form.register("metingApi")}
                />
                <FieldError>{errors.metingApi?.message}</FieldError>
              </Field>
            </SettingsRow>

            <SettingsRow
              label={t("admin.general.fields.customCss.label")}
              description={t("admin.general.fields.customCss.description")}
            >
              <Field invalid={Boolean(errors.customCss)}>
                <Controller
                  control={form.control}
                  name="customCss"
                  render={({ field }) => (
                    <LongTextField
                      label={t("admin.general.fields.customCss.label")}
                      description={t("admin.general.fields.customCss.description")}
                      value={field.value}
                      onChange={field.onChange}
                      code
                      emptyLabel={t("admin.settings.editor.empty")}
                      editLabel={t("admin.settings.editor.edit")}
                      editAriaLabel={t("admin.settings.editor.editField", {
                        field: t("admin.general.fields.customCss.label"),
                      })}
                      doneLabel={t("admin.settings.editor.done")}
                      clearLabel={t("admin.settings.editor.clear")}
                      summaryLabel={longTextSummary}
                    />
                  )}
                />
                <FieldError>{errors.customCss?.message}</FieldError>
              </Field>
            </SettingsRow>

            <SettingsRow
              label={t("admin.general.fields.customJs.label")}
              description={t("admin.general.fields.customJs.description")}
            >
              <Field invalid={Boolean(errors.customJs)}>
                <Controller
                  control={form.control}
                  name="customJs"
                  render={({ field }) => (
                    <LongTextField
                      label={t("admin.general.fields.customJs.label")}
                      description={t("admin.general.fields.customJs.description")}
                      value={field.value}
                      onChange={field.onChange}
                      code
                      emptyLabel={t("admin.settings.editor.empty")}
                      editLabel={t("admin.settings.editor.edit")}
                      editAriaLabel={t("admin.settings.editor.editField", {
                        field: t("admin.general.fields.customJs.label"),
                      })}
                      doneLabel={t("admin.settings.editor.done")}
                      clearLabel={t("admin.settings.editor.clear")}
                      summaryLabel={longTextSummary}
                    />
                  )}
                />
                <FieldError>{errors.customJs?.message}</FieldError>
              </Field>
            </SettingsRow>
          </SettingsList>
        </SettingsGroup>
      </div>

      <UnsavedChangesDialog blocker={blocker} />
    </form>
  );
}
