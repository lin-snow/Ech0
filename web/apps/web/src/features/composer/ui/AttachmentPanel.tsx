import type { LivePhotoFamily } from "@ech0/api-client";
import { Button } from "@ech0/ui/button";
import { SegmentedControl } from "@ech0/ui/segmented-control";
import { cn } from "@ech0/ui/cn";
import {
  Aperture,
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  Image as ImageIcon,
  Loader2,
  Music2,
  Upload,
  Video,
  X,
} from "lucide-react";
import { useCallback, useEffect, useRef, useState, type DragEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { isImageMedia, isVideoMedia } from "@/lib/media/heic/detect";
import { toast } from "@/lib/toast";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import {
  MEDIA_ACCEPT,
  MEDIA_LIMITS,
  type ComposerAttachment,
  type MediaKind,
} from "../model/draft";
import type { AttachmentDrafts } from "../useAttachments";

interface AttachmentPanelProps {
  drafts: AttachmentDrafts;
  onBack: () => void;
}

const KIND_KEYS = {
  image: "composer.attachment.kinds.image",
  audio: "composer.attachment.kinds.audio",
  video: "composer.attachment.kinds.video",
  live: "composer.attachment.kinds.live",
} as const satisfies Record<MediaKind, string>;

const DROPZONE_KEYS = {
  image: "composer.attachment.dropzone.image",
  audio: "composer.attachment.dropzone.audio",
  video: "composer.attachment.dropzone.video",
  live: "composer.attachment.dropzone.live",
} as const satisfies Record<MediaKind, string>;

const KIND_ICONS = {
  image: <ImageIcon aria-hidden="true" />,
  audio: <Music2 aria-hidden="true" />,
  video: <Video aria-hidden="true" />,
  live: <Aperture aria-hidden="true" />,
} as const satisfies Record<MediaKind, ReactNode>;

const MEDIA_KINDS = ["image", "audio", "video", "live"] as const satisfies readonly MediaKind[];

const FAMILY_KEYS = {
  apple: "composer.attachment.live.apple",
  android: "composer.attachment.live.android",
} as const satisfies Record<LivePhotoFamily, string>;

type PairSlot = "image" | "video";

interface LivePair {
  image: File | null;
  video: File | null;
}

const EMPTY_PAIR: LivePair = { image: null, video: null };

type PendingRemoval = { kind: "remove"; row: ComposerAttachment } | { kind: "clear" };

/**
 * The attachment editor: pick one media kind, then fill it by drag, paste, or
 * the file picker. Uploads start on add; the grid shows what each row is doing.
 */
export function AttachmentPanel({ drafts, onBack }: AttachmentPanelProps) {
  const { t } = useTranslation();
  const [kind, setKind] = useState<MediaKind>(() => drafts.attachments[0]?.kind ?? "image");
  const [family, setFamily] = useState<LivePhotoFamily>("android");
  const [dragging, setDragging] = useState<"single" | PairSlot | null>(null);
  const [pair, setPair] = useState<LivePair>(EMPTY_PAIR);
  const [pendingRemoval, setPendingRemoval] = useState<PendingRemoval | null>(null);
  const pairRef = useRef<LivePair>(EMPTY_PAIR);
  const inputRef = useRef<HTMLInputElement>(null);
  const photoInputRef = useRef<HTMLInputElement>(null);
  const videoInputRef = useRef<HTMLInputElement>(null);
  const locked = drafts.attachments.length > 0;
  const full = drafts.attachments.length >= MEDIA_LIMITS[kind];
  const appleLive = kind === "live" && family === "apple";

  const { add } = drafts;

  const resetPair = useCallback(() => {
    pairRef.current = EMPTY_PAIR;
    setPair(EMPTY_PAIR);
  }, []);

  const applyPair = useCallback(
    (next: LivePair) => {
      pairRef.current = next;
      setPair(next);
      if (next.image && next.video) add("live", [next.image, next.video], "apple");
    },
    [add],
  );

  const stageSlot = useCallback(
    (slot: PairSlot, file: File | undefined) => {
      if (!file || locked) return;
      if (slot === "image" ? !isImageMedia(file) : !isVideoMedia(file)) {
        toast.info(t("composer.attachment.reject.type"));
        return;
      }
      const current = pairRef.current;
      if (current[slot] === file) return;
      applyPair({ ...current, [slot]: file });
    },
    [applyPair, locked, t],
  );

  const stageApple = useCallback(
    (incoming: readonly File[]) => {
      if (locked || incoming.length === 0) return;
      const current = pairRef.current;
      const next: LivePair = { image: current.image, video: current.video };
      let rejected = false;
      for (const file of incoming) {
        if (isImageMedia(file)) next.image = file;
        else if (isVideoMedia(file)) next.video = file;
        else rejected = true;
      }
      if (rejected) toast.info(t("composer.attachment.reject.type"));
      if (next.image === current.image && next.video === current.video) return;
      applyPair(next);
    },
    [applyPair, locked, t],
  );

  useEffect(() => {
    if (drafts.attachments.length > 0 || (!pairRef.current.image && !pairRef.current.video)) return;
    pairRef.current = EMPTY_PAIR;
    setPair(EMPTY_PAIR);
  }, [drafts.attachments.length]);

  useEffect(() => {
    const onPaste = (event: ClipboardEvent) => {
      const files = event.clipboardData?.files;
      if (!files || files.length === 0) return;
      event.preventDefault();
      if (appleLive) {
        if (locked) add("live", files, "apple");
        else stageApple(Array.from(files));
        return;
      }
      add(kind, files, family);
    };
    window.addEventListener("paste", onPaste);
    return () => window.removeEventListener("paste", onPaste);
  }, [add, appleLive, family, kind, locked, stageApple]);

  const drop = (event: DragEvent) => {
    event.preventDefault();
    setDragging(null);
    if (event.dataTransfer.files.length > 0) add(kind, event.dataTransfer.files, family);
  };

  const dropSlot = (slot: PairSlot, event: DragEvent) => {
    event.preventDefault();
    setDragging(null);
    const files = Array.from(event.dataTransfer.files);
    if (files.length === 0) return;
    if (files.length > 1) stageApple(files);
    else stageSlot(slot, files[0]);
  };

  const hint =
    kind === "image"
      ? t("composer.attachment.dropzone.multiple", { max: MEDIA_LIMITS.image })
      : kind === "live"
        ? t("composer.attachment.live.androidHint")
        : t("composer.attachment.dropzone.single");

  return (
    <div className="flex flex-col gap-md" role="group" aria-label={t("composer.attachment.title")}>
      <header className="flex items-center justify-between">
        <Button type="button" size="sm" variant="ghost" onClick={onBack}>
          <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
          {t("composer.back")}
        </Button>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          disabled={!locked}
          onClick={() => setPendingRemoval({ kind: "clear" })}
        >
          {t("composer.clear")}
        </Button>
      </header>

      <div className="flex flex-col gap-xs">
        <span className="text-micro text-muted">{t("composer.attachment.insert")}</span>
        <SegmentedControl
          aria-label={t("composer.attachment.insert")}
          value={kind}
          onValueChange={(value) => {
            if (!value) return;
            setKind(value as MediaKind);
            resetPair();
          }}
          options={MEDIA_KINDS.map((media) => ({
            value: media,
            label: t(KIND_KEYS[media]),
            disabled: locked && media !== kind,
          }))}
        />
      </div>

      {kind === "live" ? (
        <div className="flex items-center gap-sm">
          <span className="shrink-0 text-micro text-muted">{t("composer.attachment.live.format")}</span>
          <SegmentedControl
            aria-label={t("composer.attachment.live.format")}
            value={family}
            onValueChange={(value) => {
              if (!value) return;
              setFamily(value as LivePhotoFamily);
              resetPair();
            }}
            options={(["apple", "android"] as const).map((option) => ({
              value: option,
              label: t(FAMILY_KEYS[option]),
              disabled: locked && family !== option,
            }))}
          />
        </div>
      ) : null}

      {appleLive ? (
        <>
          <div className="grid grid-cols-2 gap-sm">
            <LivePairSlot
              label={t("composer.attachment.live.stillSlot")}
              hint={t("composer.attachment.live.stillHint")}
              icon={<ImageIcon size={18} strokeWidth={1.5} className="text-muted" aria-hidden="true" />}
              file={pair.image}
              dragging={dragging === "image"}
              disabled={full}
              onClick={() => photoInputRef.current?.click()}
              onDragOver={(event) => {
                event.preventDefault();
                setDragging("image");
              }}
              onDragLeave={() => setDragging(null)}
              onDrop={(event) => dropSlot("image", event)}
            />
            <LivePairSlot
              label={t("composer.attachment.live.videoSlot")}
              hint={t("composer.attachment.live.videoHint")}
              icon={<Video size={18} strokeWidth={1.5} className="text-muted" aria-hidden="true" />}
              file={pair.video}
              dragging={dragging === "video"}
              disabled={full}
              onClick={() => videoInputRef.current?.click()}
              onDragOver={(event) => {
                event.preventDefault();
                setDragging("video");
              }}
              onDragLeave={() => setDragging(null)}
              onDrop={(event) => dropSlot("video", event)}
            />
          </div>
          <input
            ref={photoInputRef}
            type="file"
            hidden
            accept={MEDIA_ACCEPT.image}
            onChange={(event) => {
              stageSlot("image", event.target.files?.[0]);
              event.target.value = "";
            }}
          />
          <input
            ref={videoInputRef}
            type="file"
            hidden
            accept="video/*"
            onChange={(event) => {
              stageSlot("video", event.target.files?.[0]);
              event.target.value = "";
            }}
          />
        </>
      ) : (
        <>
          <button
            type="button"
            onClick={() => inputRef.current?.click()}
            onDragOver={(event) => {
              event.preventDefault();
              setDragging("single");
            }}
            onDragLeave={() => setDragging(null)}
            onDrop={drop}
            disabled={full}
            className={cn(
              "flex w-full flex-col items-center gap-xs border border-dashed px-md py-lg text-center transition-colors",
              "focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink",
              "disabled:opacity-50",
              dragging === "single" ? "border-ink bg-soft" : "border-line hover:border-line-strong",
            )}
          >
            <Upload size={18} strokeWidth={1.5} className="text-muted" aria-hidden="true" />
            <span className="text-sm text-ink">{t(DROPZONE_KEYS[kind])}</span>
            <span className="text-micro text-muted">{hint}</span>
          </button>
          <input
            ref={inputRef}
            type="file"
            hidden
            multiple={kind === "image"}
            accept={MEDIA_ACCEPT[kind]}
            onChange={(event) => {
              if (event.target.files) add(kind, event.target.files, family);
              event.target.value = "";
            }}
          />
        </>
      )}

      <div className="flex flex-col gap-xs">
        <span className="text-micro text-muted">{t("composer.attachment.preview")}</span>
        {drafts.attachments.length === 0 ? (
          <p className="border border-dashed border-line px-sm py-md text-center text-xs text-muted">
            {t("composer.attachment.empty")}
          </p>
        ) : (
          <ul className="grid grid-cols-3 gap-sm">
            {drafts.attachments.map((row, index) => (
              <AttachmentTile
                key={row.id}
                row={row}
                first={index === 0}
                last={index === drafts.attachments.length - 1}
                onRemove={() => setPendingRemoval({ kind: "remove", row })}
                onRetry={() => drafts.retry(row.id)}
                onMove={(direction) => drafts.move(row.id, direction)}
              />
            ))}
          </ul>
        )}
      </div>

      <ConfirmDialog
        open={pendingRemoval !== null}
        onOpenChange={(open) => {
          if (!open) setPendingRemoval(null);
        }}
        title={t(
          pendingRemoval?.kind === "clear"
            ? "composer.attachment.clearTitle"
            : "composer.attachment.removeTitle",
        )}
        description={
          pendingRemoval?.kind === "clear"
            ? t("composer.attachment.clearDescription")
            : t("composer.attachment.removeDescription", {
                name: pendingRemoval?.row.name ?? "",
              })
        }
        cancelLabel={t("common.cancel")}
        confirmLabel={t(
          pendingRemoval?.kind === "clear"
            ? "composer.attachment.clearConfirm"
            : "composer.attachment.removeConfirm",
        )}
        tone="danger"
        onConfirm={() => {
          if (!pendingRemoval) return;
          if (pendingRemoval.kind === "clear") drafts.clear();
          else drafts.remove(pendingRemoval.row.id);
          setPendingRemoval(null);
        }}
      />
    </div>
  );
}

function AttachmentTile({
  row,
  first,
  last,
  onRemove,
  onRetry,
  onMove,
}: {
  row: ComposerAttachment;
  first: boolean;
  last: boolean;
  onRemove: () => void;
  onRetry: () => void;
  onMove: (direction: -1 | 1) => void;
}) {
  const { t } = useTranslation();

  return (
    <li className="relative aspect-square overflow-hidden border border-line" title={row.name}>
      <AttachmentPreview row={row} />

      {row.status === "preparing" ? (
        <div className="absolute inset-0 flex flex-col items-center justify-center gap-xs bg-page/95 p-xs text-center">
          <Loader2 size={14} className="animate-spin text-muted" aria-hidden="true" />
          <p className="text-micro text-muted">{t("composer.attachment.preparing")}</p>
        </div>
      ) : null}

      {row.status === "uploading" ? (
        <div
          role="progressbar"
          aria-label={t("composer.attachment.uploading")}
          aria-valuenow={row.progress}
          aria-valuemin={0}
          aria-valuemax={100}
          className="absolute inset-x-0 bottom-0 h-0.5 bg-line"
        >
          <div className="h-full bg-accent transition-[width]" style={{ width: `${row.progress}%` }} />
        </div>
      ) : null}

      {row.status === "failed" ? (
        <div className="absolute inset-0 flex flex-col items-center justify-center gap-xs bg-page/95 p-xs text-center">
          <p className="line-clamp-2 text-micro text-muted">
            {t(row.error ?? "composer.attachment.failed")}
          </p>
          <Button type="button" size="sm" variant="outline" onClick={onRetry}>
            {t("composer.attachment.retry")}
          </Button>
        </div>
      ) : null}

      <button
        type="button"
        aria-label={t("composer.attachment.remove", { name: row.name })}
        onClick={onRemove}
        className="absolute end-1 top-1 flex size-6 items-center justify-center border border-line bg-page text-ink transition-colors hover:border-ink"
      >
        <X size={12} strokeWidth={2} aria-hidden="true" />
      </button>

      <div className="absolute inset-x-0 bottom-1 flex justify-center gap-2xs">
        <MoveButton
          disabled={first}
          label={t("composer.attachment.moveLeft")}
          icon={<ChevronLeft size={10} strokeWidth={2} aria-hidden="true" />}
          onClick={() => onMove(-1)}
        />
        <MoveButton
          disabled={last}
          label={t("composer.attachment.moveRight")}
          icon={<ChevronRight size={10} strokeWidth={2} aria-hidden="true" />}
          onClick={() => onMove(1)}
        />
      </div>
    </li>
  );
}

function AttachmentPreview({ row }: { row: ComposerAttachment }) {
  if (!row.previewFileId) {
    return (
      <span className="flex size-full items-center justify-center text-muted [&_svg]:size-6">
        {KIND_ICONS[row.kind]}
      </span>
    );
  }
  const src = api.files.contentURL(row.previewFileId);
  if (row.kind === "video") {
    return (
      <video
        src={src}
        aria-label={row.name}
        muted
        autoPlay
        loop
        playsInline
        preload="metadata"
        className="size-full bg-soft object-cover"
      />
    );
  }
  if (row.kind === "audio") {
    return (
      <span className="flex size-full flex-col items-center justify-center gap-xs p-xs pb-7 text-muted">
        <Music2 size={24} strokeWidth={1.5} aria-hidden="true" />
        <audio
          src={src}
          aria-label={row.name}
          controls
          preload="metadata"
          className="w-full"
        />
      </span>
    );
  }
  return <img src={src} alt={row.name} className="size-full object-cover" />;
}

function LivePairSlot({
  label,
  hint,
  icon,
  file,
  dragging,
  disabled,
  onClick,
  onDragOver,
  onDragLeave,
  onDrop,
}: {
  label: string;
  hint: string;
  icon: ReactNode;
  file: File | null;
  dragging: boolean;
  disabled: boolean;
  onClick: () => void;
  onDragOver: (event: DragEvent) => void;
  onDragLeave: () => void;
  onDrop: (event: DragEvent) => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      onDragOver={onDragOver}
      onDragLeave={onDragLeave}
      onDrop={onDrop}
      disabled={disabled}
      title={file?.name}
      className={cn(
        "flex min-h-28 w-full flex-col items-center justify-center gap-xs border border-dashed px-sm py-md text-center transition-colors",
        "focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-ink",
        "disabled:opacity-50",
        dragging
          ? "border-ink bg-soft"
          : file
            ? "border-line-strong"
            : "border-line hover:border-line-strong",
      )}
    >
      {icon}
      <span className="text-micro text-muted">{label}</span>
      <span className="line-clamp-2 max-w-full break-all text-xs text-ink">
        {file ? file.name : hint}
      </span>
    </button>
  );
}

function MoveButton({
  label,
  icon,
  disabled,
  onClick,
}: {
  label: string;
  icon: ReactNode;
  disabled: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
      className="flex h-6 items-center gap-2xs border border-line bg-page px-2xs text-micro text-ink-2 transition-colors hover:border-ink disabled:opacity-40"
    >
      {icon}
      {label}
    </button>
  );
}
