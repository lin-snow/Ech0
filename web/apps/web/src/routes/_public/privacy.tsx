import { createFileRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { EmptyState, PageHeader } from "../../components/ui/Page";

export const Route = createFileRoute("/_public/privacy")({
  component: PrivacyPage,
});

function PrivacyPage() {
  const { t } = useTranslation();

  return (
    <>
      <PageHeader title={t("privacy.title")} description={t("privacy.description")} />
      <EmptyState label={t("common.skeleton")} />
    </>
  );
}
