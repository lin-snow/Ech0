import { Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { useTranslation } from "react-i18next";

/** The quiet way back. */
export function AuthFooter() {
  const { t } = useTranslation();

  return (
    <footer className="mt-2xl text-xs text-ink-2">
      <Link to="/" className="inline-flex items-center gap-xs transition-colors hover:text-ink">
        <ArrowLeft size={14} aria-hidden="true" />
        {t("nav.back")}
      </Link>
    </footer>
  );
}
