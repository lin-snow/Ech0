import type { EchoExtensionDraft } from "@ech0/api-client";
import { useTranslation } from "react-i18next";
import { EchoExtension } from "@/entities/echo";

/** The card an extension becomes once the Echo is published. */
export function ExtensionPreview({ extension }: { extension: EchoExtensionDraft | null }) {
  const { t } = useTranslation();

  if (!extension) {
    return (
      <p className="border border-dashed border-line px-sm py-md text-center text-xs text-muted">
        {t("composer.extension.previewEmpty")}
      </p>
    );
  }

  return <EchoExtension extension={extension} />;
}
