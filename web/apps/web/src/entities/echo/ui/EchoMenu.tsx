import { Button } from "@ech0/ui/button";
import { Menu, MenuContent, MenuItem, MenuSeparator, MenuTrigger } from "@ech0/ui/menu";
import { cn } from "@ech0/ui/cn";
import { useNavigate } from "@tanstack/react-router";
import { MoreHorizontal, Pencil, Share2, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { errorMessageKey } from "@/api/errors";
import { useSession } from "@/api/session";
import { isAdministrator } from "@/lib/auth";
import { toast } from "@/lib/toast";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { useDeleteEchoMutation } from "../api/mutations";
import type { EchoView } from "../model/types";
import { EditEchoDialog } from "./EditEchoDialog";
import { EchoShareDialog } from "./EchoShareDialog";

export interface EchoMenuProps {
  echo: EchoView;
  /** Called after the server accepted the deletion. */
  onDeleted?: () => void;
  className?: string;
}

/**
 * The per-Echo overflow menu.
 *
 * Authors manage their own Echoes; an administrator manages everyone's except
 * private ones, which stay the author's business. With nothing to offer, the
 * trigger is not rendered at all.
 */
export function EchoMenu({ echo, onDeleted, className }: EchoMenuProps) {
  const { t } = useTranslation();
  const session = useSession();
  const navigate = useNavigate();
  const remove = useDeleteEchoMutation();
  const [confirming, setConfirming] = useState(false);
  const [editing, setEditing] = useState(false);
  const [sharing, setSharing] = useState(false);

  const viewer = session.data?.user;
  // Only the author may rewrite the body; an administrator manages visibility,
  // not words that are not theirs.
  const canEdit = viewer !== undefined && viewer.id === echo.author.id;
  const canDelete =
    viewer !== undefined &&
    (viewer.id === echo.author.id || (isAdministrator(session.data) && !echo.isPrivate));
  // A draft has no public destination yet, so its link is not worth handing out.
  const canShare = echo.status === "published";

  if (!canShare && !canEdit && !canDelete) return null;

  const confirm = () => {
    remove.mutate(echo.id, {
      onSuccess: () => {
        setConfirming(false);
        toast.success(t("echoCard.actions.deleted"));
        onDeleted?.();
      },
      onError: (error) => {
        setConfirming(false);
        toast.error(t("error.title"), t(errorMessageKey(error)));
      },
    });
  };

  return (
    <>
      <Menu>
        <MenuTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className={cn("h-[30px] w-9 p-0 text-muted/60", className)}
              aria-label={t("echoCard.actions.more")}
            />
          }
        >
          <MoreHorizontal size={16} aria-hidden="true" />
        </MenuTrigger>
        <MenuContent>
          {canShare ? (
            <MenuItem onClick={() => setSharing(true)}>
              <Share2 size={14} aria-hidden="true" />
              {t("echoCard.share.title")}
            </MenuItem>
          ) : null}
          {canShare && (canEdit || canDelete) ? <MenuSeparator /> : null}
          {canEdit ? (
            <MenuItem
              onClick={() => {
                if (echo.kind === "article") {
                  void navigate({ to: "/articles", search: { article: echo.id } });
                  return;
                }
                setEditing(true);
              }}
            >
              <Pencil size={14} aria-hidden="true" />
              {t("echoCard.actions.edit")}
            </MenuItem>
          ) : null}
          {canEdit && canDelete ? <MenuSeparator /> : null}
          {canDelete ? (
            <MenuItem tone="danger" onClick={() => setConfirming(true)}>
              <Trash2 size={14} aria-hidden="true" />
              {t("echoCard.actions.delete")}
            </MenuItem>
          ) : null}
        </MenuContent>
      </Menu>

      {sharing ? <EchoShareDialog echo={echo} open onOpenChange={setSharing} /> : null}

      {editing ? <EditEchoDialog echo={echo} open onOpenChange={setEditing} /> : null}

      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={t("echoCard.actions.deleteTitle")}
        description={t("echoCard.actions.deleteDescription")}
        cancelLabel={t("common.cancel")}
        confirmLabel={remove.isPending ? t("echoCard.actions.deleting") : t("echoCard.actions.delete")}
        tone="danger"
        pending={remove.isPending}
        onConfirm={confirm}
      />
    </>
  );
}
