import { createFileRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { z } from "zod";
import { requireSession } from "../../app/access";
import { AuthHeader } from "../../components/ui/AuthHeader";
import { DeviceApproval } from "../../features/auth";

const deviceSearchSchema = z.object({
  code: z.string().optional(),
});

export const Route = createFileRoute("/_guest/device")({
  validateSearch: deviceSearchSchema,
  beforeLoad: async ({ context, location }) => {
    await requireSession(context, location.href);
  },
  component: DevicePage,
});

function DevicePage() {
  const { t } = useTranslation();
  const { code } = Route.useSearch();

  return (
    <>
      <AuthHeader title={t("auth.device.title")} description={t("auth.device.description")} />
      <DeviceApproval initialCode={code} />
    </>
  );
}
