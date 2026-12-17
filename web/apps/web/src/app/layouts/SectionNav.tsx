import type { ParseKeys } from "i18next";
import { Link, useMatchRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import type { SectionNavGroup } from "@/app/navigation";

interface SectionNavProps {
  groups: readonly SectionNavGroup[];
  /** Accessible name for the section, e.g. `settings.title`. */
  labelKey: ParseKeys;
}

/**
 * The sidebar list inside a panel section. Grouping is visual only; every URL
 * stays flat, and the mobile drawer carries the same list.
 */
export function SectionNav({ groups, labelKey }: SectionNavProps) {
  const { t } = useTranslation();
  const matchRoute = useMatchRoute();

  return (
    <nav className="panel-nav" aria-label={t(labelKey)}>
      {groups.map((group, index) => (
        <div key={group.labelKey ?? index} className="panel-nav__group">
          {group.labelKey ? <p className="panel-nav__group-label">{t(group.labelKey)}</p> : null}
          {group.items.map(({ to, labelKey: itemLabelKey, icon: Icon, exact }) => {
            const isActive = Boolean(matchRoute({ to, fuzzy: !exact }));
            return (
              <Link
                key={to}
                to={to}
                className="panel-nav__link"
                data-active={isActive || undefined}
                aria-current={isActive ? "page" : undefined}
              >
                <Icon size={15} strokeWidth={1.6} className="shrink-0" />
                {t(itemLabelKey)}
              </Link>
            );
          })}
        </div>
      ))}
    </nav>
  );
}
