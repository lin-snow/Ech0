import { createFileRoute } from "@tanstack/react-router";
import { ShieldCheck } from "lucide-react";
import { useTranslation } from "react-i18next";
import { usePublicSettings } from "../../api/queries";
import { MarkdownContent } from "../../shared/ui/MarkdownContent";

export const Route = createFileRoute("/_public/privacy")({
  component: PrivacyPage,
});

function PrivacyPage() {
  const { t } = useTranslation();
  const { data } = usePublicSettings();
  const policy = (data?.privacyPolicy ?? "").trim();

  if (!policy) {
    return (
      <div className="privacy-state">
        <span className="privacy-state__icon" aria-hidden="true">
          <ShieldCheck size={20} strokeWidth={1.7} />
        </span>
        <p className="privacy-state__title">{t("privacy.empty.title")}</p>
        <p className="privacy-state__hint">{t("privacy.empty.hint")}</p>
      </div>
    );
  }

  return (
    <article className="privacy-policy">
      <MarkdownContent source={policy} profile="article" collapse={false} />
    </article>
  );
}
