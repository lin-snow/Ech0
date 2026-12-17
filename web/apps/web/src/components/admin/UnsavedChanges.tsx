import { useTranslation } from "react-i18next";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import type { UnsavedChangesBlocker } from "./useUnsavedChanges";

/** The confirmation paired with `useUnsavedChanges`; renders only when blocked. */
export function UnsavedChangesDialog({ blocker }: { blocker: UnsavedChangesBlocker }) {
  const { t } = useTranslation();

  if (blocker.status !== "blocked") return null;

  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!open) blocker.reset();
      }}
      title={t("admin.settings.unsavedTitle")}
      description={t("admin.settings.unsavedBody")}
      cancelLabel={t("common.cancel")}
      confirmLabel={t("common.discard")}
      tone="danger"
      onConfirm={() => blocker.proceed()}
    />
  );
}
