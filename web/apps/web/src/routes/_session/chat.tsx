import { createFileRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { requireAdministrator } from "../../app/access";
import { EmptyState, PageHeader } from "../../components/ui/Page";

export const Route = createFileRoute("/_session/chat")({
  beforeLoad: async ({ context, location }) => {
    await requireAdministrator(context, location.href);
  },
  component: ChatPage,
});

function ChatPage() {
  const { t } = useTranslation();

  return (
    <>
      <PageHeader title={t("chat.title")} description={t("chat.description")} />
      <EmptyState label={t("chat.empty")} />
    </>
  );
}
