import type { Visibility } from "@ech0/api-client";
import { Button } from "@ech0/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@ech0/ui/dialog";
import { useQuery } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toComposerAttachments } from "@/features/composer/model/fromEcho";
import { EchoComposer } from "@/features/composer/ui/EchoComposer";
import type { TagRef } from "@/shared/ui/TagLink";
import { echoEditorQuery } from "../api/queries";
import type { EchoView } from "../model/types";

export interface EditEchoDialogProps {
  echo: EchoView;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/**
 * Edits an existing Echo with the same composer that created it, so the body,
 * attachments, tags, visibility, and the extension card all stay editable.
 */
export function EditEchoDialog({ echo, open, onOpenChange }: EditEchoDialogProps) {
  const { t } = useTranslation();
  const editor = useQuery({ ...echoEditorQuery(echo.id), enabled: open });
  const wire = editor.data;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] max-w-[44rem] overflow-y-auto">
        <DialogTitle>{t("echoCard.actions.editTitle")}</DialogTitle>
        <DialogDescription>{t("echoCard.actions.editDescription")}</DialogDescription>

        {editor.isPending ? (
          <div className="flex items-center justify-center py-10 text-muted">
            <Loader2 size={18} className="animate-spin" aria-label={t("common.loading")} />
          </div>
        ) : editor.isError || !wire ? (
          <div className="flex flex-col items-center gap-sm py-10 text-sm text-muted">
            <p>{t("error.description")}</p>
            <Button type="button" variant="outline" size="sm" onClick={() => void editor.refetch()}>
              {t("error.retry")}
            </Button>
          </div>
        ) : (
          <EchoComposer
            key={wire.id}
            surface="dialog"
            onCancel={() => onOpenChange(false)}
            onPublished={() => onOpenChange(false)}
            editing={{
              id: wire.id ?? echo.id,
              initial: {
                content: wire.content ?? "",
                attachments: toComposerAttachments(wire.attachments ?? []),
                tags: (wire.tags ?? []).flatMap((tag): TagRef[] =>
                  tag.id ? [{ id: tag.id, label: tag.label ?? "" }] : [],
                ),
                visibility: (wire.visibility ?? "public") as Visibility,
                extension: wire.extension ?? null,
              },
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}
