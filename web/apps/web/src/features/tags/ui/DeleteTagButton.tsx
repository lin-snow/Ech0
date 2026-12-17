import { Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
import { toast } from "@/lib/toast";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { useDeleteTagMutation } from "../api";
import type { TagView } from "../model";

interface DeleteTagButtonProps {
  tag: TagView;
  onDeleted?: () => void;
  variant?: "icon" | "button";
}

/**
 * Deleting a tag is instance-level management. The backend keeps the Echoes
 * and only detaches the label, so the confirmation says exactly that. Render
 * it only for a viewer who may delete; the backend enforces the same rule.
 */
export function DeleteTagButton({ tag, onDeleted, variant = "icon" }: DeleteTagButtonProps) {
  const { t } = useTranslation();
  const deletion = useDeleteTagMutation();
  const [confirming, setConfirming] = useState(false);

  const confirm = () => {
    deletion.mutate(tag.id, {
      onSuccess: () => {
        setConfirming(false);
        toast.success(t("tags.deleted"));
        onDeleted?.();
      },
      onError: (error) => {
        toast.error(t("error.title"), t(errorMessageKey(error)));
      },
    });
  };

  return (
    <>
      {variant === "icon" ? (
        <button
          type="button"
          className="tag-delete"
          aria-label={t("tags.deleteLabel", { label: tag.label })}
          title={t("tags.deleteLabel", { label: tag.label })}
          onClick={() => setConfirming(true)}
        >
          <Trash2 size={13} strokeWidth={1.8} aria-hidden="true" />
        </button>
      ) : (
        <button
          type="button"
          className="tag-delete tag-delete--text"
          onClick={() => setConfirming(true)}
        >
          <Trash2 size={14} strokeWidth={1.8} aria-hidden="true" />
          {t("tags.delete")}
        </button>
      )}

      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={t("tags.deleteTitle", { label: tag.label })}
        description={t("tags.deleteDescription")}
        cancelLabel={t("common.cancel")}
        confirmLabel={deletion.isPending ? t("tags.deleting") : t("tags.delete")}
        tone="danger"
        pending={deletion.isPending}
        onConfirm={confirm}
      />
    </>
  );
}
