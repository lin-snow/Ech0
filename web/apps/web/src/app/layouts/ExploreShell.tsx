import { Link } from "@tanstack/react-router";
import {
  ArrowLeft,
  ArrowRight,
  Code2,
  Compass,
  Info,
  LogIn,
  Search,
  ShieldCheck,
  Sparkles,
} from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useInstanceIdentity } from "../../api/queries";
import { LanguageToggle } from "./LanguageToggle";
import { ThemeToggle } from "./ThemeToggle";
import { useCenterBarLead } from "./useCenterBarLead";

/** Show the configured canonical host, or the page host when unset. */
function hostOf(url: string): string {
  if (!url) return typeof window === "undefined" ? "" : window.location.host;
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

/**
 * The signed-out reading shell, shared by Explore and every public page a
 * visitor can reach from it. It deliberately shares no header with the member
 * shell: the centre column owns its title bar, and the side regions are flat
 * rails divided by hairlines. The rails drop away as the viewport narrows, and
 * their only controls move into the centre bar.
 */
export function ExploreShell({
  children,
  titleAs: Title = "h1",
}: {
  children: ReactNode;
  /** Public pages with their own `PageHeader` pass `"span"` to keep one h1. */
  titleAs?: "h1" | "span";
}) {
  const { t } = useTranslation();

  const accountLink = (
    <Link to="/login" className="explore-login">
      <LogIn size={18} strokeWidth={1.7} aria-hidden="true" />
      {t("nav.login")}
    </Link>
  );

  return (
    <div className="explore-page">
      <div className="explore-layout">
        <aside className="explore-rail explore-rail--left">{accountLink}</aside>
        <ExploreCenter titleAs={Title}>{children}</ExploreCenter>
        <ExploreRightRail />
      </div>
    </div>
  );
}

/**
 * Explore's centre column: its title bar, actions, and reading surface. The
 * member shell mounts the same column beside its own navigation and the
 * right rail.
 */
export function ExploreCenter({
  children,
  titleAs: Title = "h1",
  signedIn = false,
}: {
  children: ReactNode;
  /** Public pages with their own `PageHeader` pass `"span"` to keep one h1. */
  titleAs?: "h1" | "span";
  /** Members already have an account; the login CTA is for visitors only. */
  signedIn?: boolean;
}) {
  const { t } = useTranslation();
  const lead = useCenterBarLead();
  // Search and Explore have no in-column page heading, so their bar title is
  // the page's h1.
  const BarTitle = lead?.kind === "search" || lead?.kind === "explore" ? "h1" : Title;

  return (
    <main id="main" className="explore-center x-scrollbar">
      <header className="explore-top">
        {lead?.kind === "back" ? (
          <Link to={lead.to} className="center-back">
            <ArrowLeft size={18} strokeWidth={1.8} aria-hidden="true" />
            <span>{lead.label}</span>
          </Link>
        ) : (
          <BarTitle className="center-title">
            {lead?.kind === "search" ? (
              <Search
                className="center-title__icon"
                size={18}
                strokeWidth={1.8}
                aria-hidden="true"
              />
            ) : (
              <Compass
                className="center-title__icon"
                size={18}
                strokeWidth={1.8}
                aria-hidden="true"
              />
            )}
            <span className="center-title__label">
              {t(lead?.kind === "search" ? "search.title" : "explore.title")}
            </span>
          </BarTitle>
        )}

        <div className="explore-top__actions">
          <span className="explore-top__utils">
            <ThemeToggle />
            <LanguageToggle />
          </span>
          {signedIn ? null : (
            <Link to="/login" className="explore-top__login">
              {t("nav.login")}
              <ArrowRight size={14} aria-hidden="true" />
            </Link>
          )}
        </div>
      </header>

      {children}
    </main>
  );
}

/** Explore's right rail: instance facts, public links, and appearance controls. */
export function ExploreRightRail() {
  const { t } = useTranslation();
  const identity = useInstanceIdentity();
  const label = identity.label || t("brand.name");

  return (
    <aside className="explore-rail explore-rail--right">
      <header className="explore-side__head">
        <Sparkles size={16} strokeWidth={1.8} aria-hidden="true" />
        {t("explore.discover")}
      </header>

      <section className="explore-section">
        <h2 className="explore-section__title">{t("explore.about.title")}</h2>
        <p className="explore-section__hint">{t("explore.about.hint")}</p>
        <p className="explore-side__name">{label}</p>
        <dl className="explore-facts">
          <div className="explore-fact">
            <dt>{t("explore.about.server")}</dt>
            <dd>{hostOf(identity.serverUrl)}</dd>
          </div>
          <div className="explore-fact">
            <dt>{t("explore.about.version")}</dt>
            <dd>{identity.version}</dd>
          </div>
        </dl>
      </section>

      <section className="explore-section">
        <h2 className="explore-section__title">{t("explore.linksTitle")}</h2>
        <p className="explore-section__hint">{t("explore.linksHint")}</p>
        <nav className="explore-links" aria-label={t("explore.linksLabel")}>
          <Link to="/search" className="explore-link">
            <Search size={14} aria-hidden="true" />
            {t("nav.search")}
          </Link>
          <Link to="/about" className="explore-link">
            <Info size={14} aria-hidden="true" />
            {t("about.title")}
          </Link>
          <Link to="/privacy" className="explore-link">
            <ShieldCheck size={14} aria-hidden="true" />
            {t("privacy.title")}
          </Link>
          <a
            href="https://github.com/lin-snow/Ech0"
            target="_blank"
            rel="noreferrer"
            className="explore-link"
          >
            <Code2 size={14} aria-hidden="true" />
            {t("explore.source")}
          </a>
        </nav>
      </section>

      <div className="explore-side__utils">
        <ThemeToggle />
        <LanguageToggle />
      </div>

      <p className="explore-side__foot">
        <a href="https://github.com/lin-snow/Ech0" target="_blank" rel="noreferrer">
          {t("home.powered")}
        </a>
      </p>
    </aside>
  );
}
