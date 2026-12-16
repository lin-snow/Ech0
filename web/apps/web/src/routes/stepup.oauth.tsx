import { createFileRoute } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import { useTranslation } from "react-i18next";

/** The OAuth step-up popup lands here; the provider reports back and closes it. */
export const Route = createFileRoute("/stepup/oauth")({
  component: OAuthStepUpReturn,
});

function OAuthStepUpReturn() {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-dvh items-center justify-center gap-sm bg-page text-sm text-muted">
      <Loader2 size={16} className="animate-spin motion-reduce:animate-none" aria-hidden="true" />
      {t("stepUp.completing")}
    </div>
  );
}
