import { createFileRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { AboutPanel } from "../../components/ui/AboutPanel";
import { PageHeader } from "../../components/ui/Page";

export const Route = createFileRoute("/_public/about")({
  component: AboutPage,
});

function AboutPage() {
  const { t } = useTranslation();

  return (
    <>
      <PageHeader title={t("about.title")} description={t("about.description")} />
      <div className="max-w-[28rem]">
        <AboutPanel />
      </div>
    </>
  );
}
