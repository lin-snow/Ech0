import type { NotificationPreference } from "@ech0/api-client";
import { Button } from "@ech0/ui/button";
import { Switch } from "@ech0/ui/switch";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
import { SettingsGroup, SettingsList } from "@/components/admin/Settings";
import { notificationPreferencesQuery, useConfigurePreference } from "../api";

type StateKey =
  | "notifications.preferences.states.policy"
  | "notifications.preferences.states.overridden"
  | "notifications.preferences.states.instanceOff"
  | "notifications.preferences.states.locked";

function stateKey(preference: NotificationPreference): StateKey {
  if (preference.category === "security") return "notifications.preferences.states.locked";
  if (!preference.siteEnabled) return "notifications.preferences.states.instanceOff";
  if (preference.overridden) return "notifications.preferences.states.overridden";
  return "notifications.preferences.states.policy";
}

/**
 * The personal channel matrix. The instance policy is the floor: an account
 * narrows it or follows it, and clearing an override restores the default.
 */
export function NotificationPreferences() {
  const { t } = useTranslation();
  const { data, isPending, isError, error, refetch } = useQuery(notificationPreferencesQuery);
  const configure = useConfigurePreference();

  if (isPending) {
    return (
      <div className="flex max-w-[32rem] flex-col gap-xl py-1">
        <SettingsGroup>
          <SettingsList>
            {[0, 1, 2].map((index) => (
              <div key={index} className="flex items-center justify-between gap-md px-lg py-md">
                <span className="h-3.5 w-28 animate-pulse bg-soft" />
                <span className="h-5 w-9 animate-pulse bg-soft" />
              </div>
            ))}
          </SettingsList>
        </SettingsGroup>
      </div>
    );
  }

  if (isError) {
    return (
      <div className="flex max-w-[32rem] flex-col items-start gap-sm py-1" role="alert">
        <p className="text-sm text-muted">{t(errorMessageKey(error))}</p>
        <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>
          {t("notifications.actions.retry")}
        </Button>
      </div>
    );
  }

  return (
    <div className="flex max-w-[32rem] flex-col gap-xl py-1">
      <header className="flex flex-col gap-2xs px-xs">
        <h2 className="text-sm font-semibold tracking-title text-ink">
          {t("notifications.preferences.title")}
        </h2>
        <p className="text-xs leading-relaxed text-muted">
          {t("notifications.preferences.description")}
        </p>
      </header>

      <SettingsGroup>
        <SettingsList>
          {data.map((preference) => {
            const locked = preference.category === "security";
            const pending =
              configure.isPending &&
              configure.variables?.category === preference.category &&
              configure.variables.channel === preference.channel;
            const disabled = !preference.siteEnabled || locked || pending;

            return (
              <div
                key={`${preference.category}:${preference.channel}`}
                className="flex items-start justify-between gap-md px-lg py-md"
              >
                <div className="min-w-0">
                  <span className="text-sm font-medium tracking-ui text-ink">
                    {t(`notifications.preferences.categories.${preference.category}`)}
                  </span>
                  <p className="mt-2xs text-xs leading-relaxed text-muted">
                    {t(stateKey(preference))}
                  </p>
                  {preference.overridden && !locked ? (
                    <button
                      type="button"
                      disabled={pending}
                      className="mt-xs text-xs font-medium text-accent hover:underline disabled:opacity-50"
                      onClick={() =>
                        configure.mutate({
                          category: preference.category,
                          channel: preference.channel,
                        })
                      }
                    >
                      {t("notifications.preferences.reset")}
                    </button>
                  ) : null}
                </div>
                <Switch
                  className="shrink-0"
                  checked={locked ? true : preference.enabled}
                  disabled={disabled}
                  aria-label={t(`notifications.preferences.categories.${preference.category}`)}
                  onCheckedChange={(checked) =>
                    configure.mutate({
                      category: preference.category,
                      channel: preference.channel,
                      enabled: checked,
                    })
                  }
                />
              </div>
            );
          })}
        </SettingsList>
      </SettingsGroup>

      <p className="px-xs text-xs leading-relaxed text-muted">
        {t("notifications.preferences.footnote")}
      </p>
    </div>
  );
}
