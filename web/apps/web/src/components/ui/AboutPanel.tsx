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
    <div className="about-panel">
      <header className="about-hero">
        <span className="about-hero__mark">
          <BrandMark size={44} />
        </span>
        <div className="about-hero__copy">
          <div className="about-hero__title">
            <h2 className="about-hero__name">{t("brand.name")}</h2>
            <span className="about-hero__version">
              {t("about.versionLine", { version: identity.version })}
            </span>
          </div>
          <p className="about-hero__tagline">{t("about.tagline")}</p>
        </div>
      </header>

      <p className="about-lead">{t("about.lead")}</p>

      <section className="about-links-section" aria-labelledby="about-links-title">
        <h3 id="about-links-title" className="about-section-title">
          {t("about.linksTitle")}
        </h3>
        <div className="about-links">
          {rows.map((row) => (
            <a
              key={row.label}
              href={row.href}
              target="_blank"
              rel="noreferrer"
              className="about-link"
            >
              <span className="about-link__label">{row.label}</span>
              <span className="about-link__value">
                {row.value}
                <ArrowUpRight
                  className="about-link__arrow"
                  size={15}
                  strokeWidth={1.8}
                  aria-hidden="true"
                />
              </span>
            </a>
          ))}
        </div>
      </section>
    </div>
  );
}
