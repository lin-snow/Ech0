import { Button } from "@ech0/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@ech0/ui/dialog";
import { Input } from "@ech0/ui/input";
import { Check, Copy, Share2, X } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "@/lib/toast";
import { Avatar } from "@/shared/ui/Avatar";
import type { EchoView } from "../model/types";
import { ECHO_VISIBILITY } from "./visibility";

export interface EchoShareDialogProps {
  echo: EchoView;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/**
 * The shareable destination of one Echo, with a copy action that confirms
 * itself in place and the platform share sheet when the browser offers one.
 */
export function EchoShareDialog({ echo, open, onOpenChange }: EchoShareDialogProps) {
  const { t } = useTranslation();
  const labelId = useId();
  const [copied, setCopied] = useState(false);
  const resetTimer = useRef<number | null>(null);

  const url = `${window.location.origin}${
    echo.kind === "article" ? `/articles/${echo.id}` : `/echo/${echo.id}`
  }`;
  const title = echo.title.trim();
  const preview = echo.excerpt.trim() || echo.content.trim();
  const canNativeShare = typeof navigator !== "undefined" && typeof navigator.share === "function";

  useEffect(
    () => () => {
      if (resetTimer.current !== null) window.clearTimeout(resetTimer.current);
    },
    [],
  );

  const copyLink = async () => {
    try {
      if (!navigator.clipboard?.writeText) throw new Error("clipboard unavailable");
      await navigator.clipboard.writeText(url);
      setCopied(true);
      if (resetTimer.current !== null) window.clearTimeout(resetTimer.current);
      resetTimer.current = window.setTimeout(() => {
        resetTimer.current = null;
        setCopied(false);
      }, 1800);
    } catch {
      toast.error(t("echoCard.share.copyFailed"));
    }
  };

  const nativeShare = async () => {
    if (typeof navigator.share !== "function") return;
    try {
      await navigator.share({
        title: title || echo.author.displayName,
        url,
      });
      onOpenChange(false);
    } catch (error) {
      if (error instanceof DOMException && error.name === "AbortError") return;
      toast.error(t("echoCard.share.shareFailed"));
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[28rem]">
        <header className="flex items-start justify-between gap-sm">
          <div className="min-w-0">
            <DialogTitle>{t("echoCard.share.title")}</DialogTitle>
            <DialogDescription className="mt-2xs">
              {t(ECHO_VISIBILITY[echo.visibility].hint)}
            </DialogDescription>
          </div>
          <DialogClose
            render={
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("common.close")}
                className="-mt-xs -mr-xs shrink-0"
              />
            }
          >
            <X size={16} aria-hidden="true" />
          </DialogClose>
        </header>

        <div className="flex items-start gap-sm border border-line bg-soft p-md">
          <Avatar
            name={echo.author.displayName}
            src={echo.author.avatarUrl || undefined}
            className="size-8 shrink-0"
          />
          <div className="min-w-0 flex-1">
            <div className="flex min-w-0 items-center gap-xs">
              <span className="truncate text-compact font-medium text-ink">
                {echo.author.displayName}
              </span>
              <span className="truncate text-meta text-muted">@{echo.author.username}</span>
            </div>
            {title ? (
              <p className="mt-2xs line-clamp-1 text-compact font-medium text-ink">{title}</p>
            ) : null}
            {preview ? (
              <p className="mt-2xs line-clamp-2 text-meta leading-relaxed text-ink-2">{preview}</p>
            ) : null}
          </div>
        </div>

        <div className="flex flex-col gap-xs">
          <span id={labelId} className="text-meta font-medium text-ink-2">
            {t("echoCard.share.linkLabel")}
          </span>
          <div className="flex items-stretch gap-sm">
            <Input
              readOnly
              value={url}
              aria-labelledby={labelId}
              onFocus={(event) => event.currentTarget.select()}
              onClick={(event) => event.currentTarget.select()}
              className="min-w-0 flex-1 font-mono text-xs text-ink-2"
            />
            <Button
              type="button"
              variant={copied ? "secondary" : "primary"}
              size="md"
              className="min-w-[6.5rem] shrink-0"
              onClick={() => void copyLink()}
            >
              {copied ? (
                <Check size={14} aria-hidden="true" />
              ) : (
                <Copy size={14} aria-hidden="true" />
              )}
              {copied ? t("echoCard.share.copied") : t("echoCard.share.copyLink")}
            </Button>
          </div>
        </div>

        {canNativeShare ? (
          <Button
            type="button"
            variant="outline"
            size="md"
            className="w-full"
            onClick={() => void nativeShare()}
          >
            <Share2 size={14} aria-hidden="true" />
            {t("echoCard.share.native")}
          </Button>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
