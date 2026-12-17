import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { settingKeys, settingQuery } from "@/features/settings/api";
import { toast } from "@/lib/toast";
import type { SettingKey, SettingsValueMap } from "@ech0/api-client";

/** Mounted storage is a separate read; saving the S3 group invalidates it. */
export const adminStorageKeys = {
  all: ["admin-storage"] as const,
  mounts: ["admin-storage", "mounts"] as const,
};

/**
 * Hot groups keep reporting "pending" until the runtime catches up, so the
 * shared setting query polls while an apply is in flight.
 */
// The instance-wide upload target; `setting.s3` only adds an S3 backend to it.
export const storageSettingQuery = settingQuery("setting.storage");
export const s3SettingQuery = settingQuery("setting.s3");
export const egressSettingQuery = settingQuery("setting.egress");
export const backupSettingQuery = settingQuery("setting.backup");
export const captchaSettingQuery = settingQuery("setting.auth.captcha");

/** What the server currently exposes for uploads; read-only in this page. */
export const storageMountsQuery = queryOptions({
  queryKey: adminStorageKeys.mounts,
  queryFn: () => api.storages.list(),
  staleTime: 30_000,
});

export interface AdminSettingSaveInput<K extends SettingKey> {
  /** Only the fields the form marked dirty; omitted fields keep their value. */
  patch: Partial<SettingsValueMap[K]>;
  /** Secret fields to erase; an omitted secret keeps its stored value. */
  clearSecrets?: string[];
}

/**
 * Saving a settings group is form-driven: the page maps field violations onto
 * the form, so only the success toast lives here. A failed request reaches the
 * caller through `mutateAsync`.
 */
export function useAdminSettingSave<K extends SettingKey>(key: K) {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ patch, clearSecrets }: AdminSettingSaveInput<K>) =>
      api.settings.update(key, patch, { clearSecrets }),
    onSuccess: (setting) => {
      queryClient.setQueryData(settingKeys.detail(key), setting);
      // Both groups shape the upload targets: the mounts follow the S3 config,
      // and disabling S3 leaves the server free to reset the default.
      if ((key as SettingKey) === "setting.s3") {
        void queryClient.invalidateQueries({ queryKey: adminStorageKeys.mounts });
        void queryClient.invalidateQueries({ queryKey: settingKeys.detail("setting.storage") });
      } else if ((key as SettingKey) === "setting.storage") {
        void queryClient.invalidateQueries({ queryKey: adminStorageKeys.mounts });
      }
      toast.success(t("admin.settings.saved"));
    },
  });
}

/** Retry the current desired revision without bumping it. */
export function useAdminSettingReconcile<K extends SettingKey>(key: K) {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: () => api.settings.reconcile(key),
    onSuccess: (setting) => {
      queryClient.setQueryData(settingKeys.detail(key), setting);
      toast.success(t("admin.settings.reconciled"));
    },
    onError: (error) => {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}
