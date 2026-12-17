import { queryOptions, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey, isSessionStale } from "@/api/errors";
import { publicSettingsKeys } from "@/api/keys";
import { toast } from "@/lib/toast";
import type { SettingKey, SettingsValueMap } from "@ech0/api-client";

/** Settings are addressed by group key; the group is its own cache entry. */
export const settingKeys = {
  all: ["settings"] as const,
  detail: (id: string) => [...settingKeys.all, id] as const,
};

/**
 * One settings group. A pending revision is polled until the runtime applies
 * it, so the status badge settles without the user refreshing.
 */
export function settingQuery<K extends SettingKey>(key: K) {
  return queryOptions({
    queryKey: settingKeys.detail(key),
    queryFn: () => api.settings.get(key),
    refetchInterval: (query) => (query.state.data?.status === "pending" ? 2000 : false),
  });
}

export interface UpdateSettingInput<K extends SettingKey> {
  /** Only the fields the form marked dirty; omitted fields keep their value. */
  patch: Partial<SettingsValueMap[K]>;
  /** Secret fields to erase; an omitted secret keeps its stored value. */
  clearSecrets?: string[];
}

export function useUpdateSetting<K extends SettingKey>(key: K) {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: ({ patch, clearSecrets }: UpdateSettingInput<K>) =>
      api.settings.update(key, patch, { clearSecrets }),
    onSuccess: (setting) => {
      queryClient.setQueryData(settingKeys.detail(key), setting);
      if (key === "setting.system") {
        void queryClient.invalidateQueries({ queryKey: publicSettingsKeys.all });
      }
      toast.success(t("admin.settings.saved"));
    },
    onError: (error) => {
      if (isSessionStale(error)) return;
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}

export function useReconcileSetting<K extends SettingKey>(key: K) {
  const queryClient = useQueryClient();
  const { t } = useTranslation();

  return useMutation({
    mutationFn: () => api.settings.reconcile(key),
    onSuccess: (setting) => {
      queryClient.setQueryData(settingKeys.detail(key), setting);
      toast.success(t("admin.settings.reconciled"));
    },
    onError: (error) => {
      if (isSessionStale(error)) return;
      toast.error(t("error.title"), t(errorMessageKey(error)));
    },
  });
}
