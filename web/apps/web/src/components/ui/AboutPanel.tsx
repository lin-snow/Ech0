import { ArrowUpRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useInstanceIdentity } from "@/api/queries";
import { BrandMark } from "@/components/ui/Brand";

const SOURCE_URL = "https://github.com/lin-snow/Ech0";
const LICENSE_URL = "https://github.com/lin-snow/Ech0/blob/main/LICENSE";
const WEBSITE_URL = "https://www.ech0.app/";
const AUTHOR_URL = "https://github.com/lin-snow";

/**
 * The project colophon: what Ech0 is, which build this instance runs, and
 * where to find the source.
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
    <div className="about-panel">
      <header className="about-header">
        <span className="about-header__mark">
          <BrandMark size={46} />
        </span>
        <div className="about-header__body">
          <div className="about-header__title">
            <h2 className="about-header__name">{t("brand.name")}</h2>
            <span className="about-header__version">
              {t("about.versionLine", { version: identity.version })}
            </span>
          </div>
          <p className="about-header__tagline">{t("about.tagline")}</p>
        </div>
      </header>

      <dl className="about-facts">
        {rows.map((row) => (
          <div key={row.label} className="about-fact">
            <dt>{row.label}</dt>
            <dd>
              <a href={row.href} target="_blank" rel="noreferrer">
                {row.value}
                <ArrowUpRight size={14} strokeWidth={1.8} aria-hidden="true" />
              </a>
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
