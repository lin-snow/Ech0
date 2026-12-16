import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { BrandMark } from "@/components/ui/Brand";
import { LOCALE_ENDONYMS, type AppLocale } from "@/lib/i18n/locales";
import { ThemeToggle } from "@/app/layouts/ThemeToggle";

interface AuthHeaderProps {
  title: string;
  description?: string;
}

/**
 * The brand line: the mark stays left, the visitor's own controls sit
 * against the right edge. The page's word is kept for screen readers.
 */
export function AuthHeader({ title, description }: AuthHeaderProps) {
  const { t, i18n } = useTranslation();
  const current: AppLocale = i18n.language.startsWith("zh") ? "zh-CN" : "en-US";
  const other: AppLocale = current === "zh-CN" ? "en-US" : "zh-CN";

  return (
    <header className="mb-xl">
      <div className="flex items-center justify-between gap-md border-b border-line-strong pb-md">
        <Link
          to="/"
          className="flex w-fit items-center gap-sm transition-opacity hover:opacity-70 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
        >
          <BrandMark size={32} />
          <span className="font-sans text-base leading-none font-bold tracking-tight">
            {t("brand.name")}
          </span>
        </Link>
        <div className="flex items-center gap-xs text-xs text-ink-2">
          <button
            type="button"
            onClick={() => void i18n.changeLanguage(other)}
            className="transition-colors hover:text-ink"
            aria-label={t("nav.language")}
          >
            {LOCALE_ENDONYMS[other]}
          </button>
          <ThemeToggle />
        </div>
      </div>
      <h1 className="sr-only">{title}</h1>
      {description ? (
        <p className="mt-md text-sm leading-relaxed text-muted">{description}</p>
      ) : null}
    </header>
  );
}
