import { cn } from "@ech0/ui/cn";
import type { Session } from "@ech0/api-client";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { api } from "../../../api/client";
import { sessionKeys } from "../../../api/keys";
import { sessionQuery } from "../../../api/session";
import { useTheme, type ThemeMode } from "../../../app/providers/theme";
import i18n from "../../../lib/i18n";
import { LOCALE_ENDONYMS, SUPPORTED_LOCALES, type AppLocale } from "../../../lib/i18n/locales";

export const Route = createFileRoute("/_overlay/settings/appearance")({
  component: AppearanceSettings,
});

interface Choice<T extends string> {
  value: T;
  label: string;
}

/**
 * A titled row of pills. The selected pill is accent-tinted rather than a white
 * card, so the sheet keeps one surface instead of stacking panels.
 */
function ChoiceRow<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: T;
  options: readonly Choice<T>[];
  onChange: (value: T) => void;
}) {
  return (
    <section className="flex flex-col gap-sm">
      <h2 className="text-sm font-medium text-ink">{label}</h2>
      <div role="group" aria-label={label} className="flex flex-wrap gap-sm">
        {options.map((option) => {
          const active = option.value === value;
          return (
            <button
              key={option.value}
              type="button"
              aria-pressed={active}
              onClick={() => onChange(option.value)}
              className={cn(
                "h-9 border px-md text-sm font-medium transition-colors",
                active
                  ? "border-accent bg-accent-soft text-accent"
                  : "border-line text-ink hover:bg-hover",
              )}
            >
              {option.label}
            </button>
          );
        })}
      </div>
    </section>
  );
}

/**
 * Theme and language. The language also writes `User.locale`, so the choice
 * follows the account to another device instead of staying in this browser.
 */
function AppearanceSettings() {
  const { t } = useTranslation();
  const { mode, setMode } = useTheme();
  const queryClient = useQueryClient();
  const { data: session } = useQuery(sessionQuery);
  // i18n reports a full tag after init but a caller may still hold a base tag.
  const language: AppLocale = i18n.language.startsWith("zh") ? "zh-CN" : "en-US";

  const changeLanguage = (locale: AppLocale) => {
    void i18n.changeLanguage(locale);
    const user = session?.user;
    if (!user || user.locale === locale) return;

    // Best effort: the UI already switched, and a failed write must not undo it.
    void api.users
      .updateCurrent({
        username: user.username,
        nickname: user.nickname,
        email: user.email,
        avatarFileId: user.avatarFileId,
        locale,
        timezone: user.timeZone,
        expectedVersion: String(user.version),
      })
      .then((next) => {
        queryClient.setQueryData(sessionKeys.all, (previous: Session | null) =>
          previous ? { ...previous, user: next } : previous,
        );
      })
      .catch(() => undefined);
  };

  return (
    <div className="flex max-w-[28rem] flex-col gap-xl py-1">
      <ChoiceRow<ThemeMode>
        label={t("appearance.theme")}
        value={mode}
        options={[
          { value: "light", label: t("appearance.light") },
          { value: "dark", label: t("appearance.dark") },
        ]}
        onChange={setMode}
      />

      <ChoiceRow<AppLocale>
        label={t("appearance.language")}
        value={language}
        options={SUPPORTED_LOCALES.map((value) => ({
          value,
          label: LOCALE_ENDONYMS[value],
        }))}
        onChange={changeLanguage}
      />
    </div>
  );
}
