import { Link, createFileRoute } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { useTranslation } from "react-i18next";
import { BrandMark } from "../components/ui/Brand";

export const Route = createFileRoute("/widget")({
  component: WidgetPage,
});

/** Embed target: the host page supplies the frame, so there is no chrome. */
function WidgetPage() {
  const { t } = useTranslation();

  return (
    <div className="relative flex min-h-dvh flex-col items-center justify-center px-6">
      <Link to="/" className="icon-btn absolute top-3 left-3" aria-label={t("nav.back")}>
        <ArrowLeft size={18} />
      </Link>
      <div className="flex w-full max-w-[24rem] flex-col items-center gap-3 text-center">
        <BrandMark size={40} />
        <h1 className="font-display text-3xl font-bold tracking-tight">{t("widget.title")}</h1>
        <p className="text-sm text-muted">{t("widget.skeleton")}</p>
      </div>
    </div>
  );
}
