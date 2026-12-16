import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";

/** Registration is closed: say so once, then offer the only next step. */
export function RegistrationClosed({ redirect }: { redirect?: string }) {
  const { t } = useTranslation();

  return (
    <div className="flex flex-col gap-lg">
      <p className="text-sm leading-relaxed text-muted">{t("auth.register.closedDescription")}</p>
      <Link
        to="/login"
        search={{ redirect }}
        className="text-sm font-medium text-ink underline decoration-muted underline-offset-4 hover:decoration-ink"
      >
        {t("auth.register.signIn")}
      </Link>
    </div>
  );
}
