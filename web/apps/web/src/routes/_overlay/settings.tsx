import { Link, Outlet, createFileRoute, useMatchRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { SETTINGS_NAV } from "../../app/navigation";

export const Route = createFileRoute("/_overlay/settings")({
  component: SettingsSheet,
});

/**
 * Personal preferences share the panel with notifications: tabs across the
 * top, one section at a time. Switching a tab replaces the history entry so
 * the panel's back control still returns to the reading surface.
 */
function SettingsSheet() {
  const { t } = useTranslation();
  const matchRoute = useMatchRoute();

  return (
    <>
      <nav className="sheet-tabs sheet-tabs--wrap x-scrollbar" aria-label={t("settings.title")}>
        {SETTINGS_NAV.flatMap((group) => group.items).map((item) => {
          const active = Boolean(matchRoute({ to: item.to, fuzzy: !item.exact }));
          return (
            <Link
              key={item.to}
              to={item.to}
              replace
              className="sheet-tab"
              data-active={active || undefined}
              aria-current={active ? "page" : undefined}
            >
              {t(item.labelKey)}
            </Link>
          );
        })}
      </nav>

      <div className="sheet__body x-scrollbar">
        <Outlet />
      </div>
    </>
  );
}
