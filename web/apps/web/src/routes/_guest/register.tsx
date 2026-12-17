import { createFileRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { z } from "zod";
import { requireAnonymous } from "../../app/access";
import { AuthHeader } from "../../components/ui/AuthHeader";
import {
  authMethodsQuery,
  RegisterForm,
  RegistrationClosed,
  useAuthMethods,
} from "../../features/auth";

const registerSearchSchema = z.object({
  redirect: z.string().optional(),
});

export const Route = createFileRoute("/_guest/register")({
  validateSearch: registerSearchSchema,
  beforeLoad: async ({ context, search }) => {
    await requireAnonymous(context, search.redirect);
    await context.queryClient.ensureQueryData(authMethodsQuery);
  },
  component: RegisterPage,
});

function RegisterPage() {
  const { t } = useTranslation();
  const { redirect } = Route.useSearch();
  const { data: methods } = useAuthMethods();
  const closed = methods ? !methods.allowRegister : false;

  return (
    <>
      <AuthHeader title={t(closed ? "auth.register.closedTitle" : "auth.register.title")} />
      {closed ? <RegistrationClosed redirect={redirect} /> : <RegisterForm redirect={redirect} />}
    </>
  );
}
