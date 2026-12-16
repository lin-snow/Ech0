import { createFileRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { PageHeader, PostSkeleton } from "../../components/ui/Page";

export const Route = createFileRoute("/_public/u/$username")({
  component: ProfilePage,
});

function ProfilePage() {
  const { t } = useTranslation();
  const { username } = Route.useParams();

  return (
    <>
      <PageHeader title={`@${username}`} description={t("profile.description")} />
      <PostSkeleton />
      <PostSkeleton />
    </>
  );
}
