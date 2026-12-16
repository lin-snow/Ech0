import { createFileRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { AuthHeader } from "../../components/ui/AuthHeader";
import { SetupForm } from "../../features/setup";

export const Route = createFileRoute("/_setup/setup")({
  component: SetupPage,
});

function SetupPage() {
  const { t } = useTranslation();

  return (
    <>
      <AuthHeader title={t("auth.setup.title")} description={t("auth.setup.description")} />
      <SetupForm />
    </>
  );
}
