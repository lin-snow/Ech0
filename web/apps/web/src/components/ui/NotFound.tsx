import { Link } from "@tanstack/react-router";
import { buttonVariants } from "@ech0/ui/button";
import { useTranslation } from "react-i18next";

export function NotFound() {
  const { t } = useTranslation();

  return (
    <div className="flex min-h-dvh flex-col items-center justify-center px-6 text-center">
      <p className="font-display text-7xl leading-none font-bold tracking-tight text-muted italic sm:text-8xl">
        404
      </p>
      <h1 className="mt-4 text-lg font-semibold">{t("notFound.title")}</h1>
      <p className="mt-1.5 max-w-[20rem] text-sm text-muted">{t("notFound.description")}</p>
      <Link to="/" className={buttonVariants({ variant: "secondary", className: "mt-5" })}>
        {t("notFound.back")}
      </Link>
    </div>
  );
}
