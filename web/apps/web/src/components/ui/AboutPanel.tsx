import { ArrowUpRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useInstanceIdentity } from "@/api/queries";
import { BrandMark } from "@/components/ui/Brand";

const SOURCE_URL = "https://github.com/lin-snow/Ech0";
const LICENSE_URL = "https://github.com/lin-snow/Ech0/blob/main/LICENSE";
const WEBSITE_URL = "https://www.ech0.app/";
const AUTHOR_URL = "https://github.com/lin-snow";

/**
 * The project card: what Ech0 is, which build this instance runs, and where to
 * find the source. Shared by the About tab and the public /about page so the
 * two never drift into separate half-filled pages.
 */
export function AboutPanel() {
  const { t } = useTranslation();
  const identity = useInstanceIdentity();

  const rows = [
    { label: t("about.author"), value: "lin-snow", href: AUTHOR_URL },
    { label: t("about.license"), value: "AGPL-3.0", href: LICENSE_URL },
    { label: t("about.source"), value: "lin-snow/Ech0", href: SOURCE_URL },
    { label: t("about.website"), value: "ech0.app", href: WEBSITE_URL },
  ];

  return (
    <div className="flex flex-col gap-lg">
      <div className="flex items-center gap-md">
        <BrandMark size={40} />
        <div className="flex min-w-0 flex-1 flex-col gap-2xs">
          <span className="text-base font-semibold">{t("brand.name")}</span>
          <span className="text-xs text-muted">
            {t("about.versionLine", { version: identity.version })}
          </span>
        </div>
      </div>

      <dl className="flex flex-col gap-sm text-sm">
        {rows.map((row) => (
          <div key={row.label} className="flex items-center gap-md">
            <dt className="text-muted">{row.label}</dt>
            <dd className="ml-auto min-w-0 truncate">
              <a
                href={row.href}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-2xs font-medium transition-colors hover:text-muted"
              >
                {row.value}
                <ArrowUpRight size={12} strokeWidth={2} aria-hidden="true" />
              </a>
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
