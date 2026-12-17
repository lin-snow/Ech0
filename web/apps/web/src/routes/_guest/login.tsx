import { createFileRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { z } from "zod";
import { requireAnonymous } from "../../app/access";
import { AuthHeader } from "../../components/ui/AuthHeader";
import { authMethodsQuery, LoginForm } from "../../features/auth";

const loginSearchSchema = z.object({
  redirect: z.string().optional(),
  oauth: z.string().optional(),
});

export const Route = createFileRoute("/_guest/login")({
  validateSearch: loginSearchSchema,
  beforeLoad: async ({ context, search }) => {
    await requireAnonymous(context, search.redirect);
    await context.queryClient.ensureQueryData(authMethodsQuery);
  },
  component: LoginPage,
});

function LoginPage() {
  const { t } = useTranslation();
  const { redirect, oauth } = Route.useSearch();
  const notice = oauth === "unlinked" ? t("auth.login.oauthUnlinked") : undefined;

  return (
    <>
      <AuthHeader title={t("auth.login.title")} />
      <LoginForm redirect={redirect} notice={notice} />
    </>
  );
}
