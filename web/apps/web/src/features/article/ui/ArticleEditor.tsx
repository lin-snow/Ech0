import type { Echo, Visibility } from "@ech0/api-client";
import { Button } from "@ech0/ui/button";
import { Menu, MenuContent, MenuItem, MenuSeparator, MenuTrigger } from "@ech0/ui/menu";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Copy, Eye, ImagePlus, MoreHorizontal, Trash2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { useSession } from "@/api/session";
import {
  countWords,
  useDeleteEchoMutation,
  usePublishEchoMutation,
  useUnpublishEchoMutation,
} from "@/entities/echo";
import { VisibilityMenu } from "@/features/composer";
import { TagPicker } from "@/features/tags";
import { useUploadStorage } from "@/features/uploads/useUploadStorage";
import { formatRelativeTime } from "@/lib/date";
import { referencedFileIds } from "@/lib/fileReference";
import { isImageMedia } from "@/lib/media/heic/detect";
import { prepareImageSources } from "@/lib/media/heic/prepare";
import { WasmHeicTranscoder } from "@/lib/media/heic/wasmTranscoder";
import { toast } from "@/lib/toast";
import { Avatar } from "@/shared/ui/Avatar";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import type { TagRef } from "@/shared/ui/TagLink";
import type { EditorSelection } from "@/lib/markdown";
import { useMarkdownEditing } from "@/lib/useMarkdownEditing";
import { MarkdownToolbar } from "@/shared/ui/MarkdownToolbar";
import { articleEditorKey } from "../api";
import {
  attachmentUrl,
  insertArticleImages,
  type UploadedArticleImage,
} from "../model";
import { useArticleDraft } from "../useArticleDraft";
import { ArticlePreviewDialog } from "./ArticlePreviewDialog";

interface ArticleEditorProps {
  echo: Echo;
  onDeleted: () => void;
  onClose?: () => void;
  onStatusChange?: (status: "draft" | "published", id: string) => void;
}

const IMAGE_ACCEPT = "image/*,.heic,.heif";

const wasmHeicTranscoder = new WasmHeicTranscoder();

function discardFiles(ids: readonly string[]) {
  for (const id of ids) void api.files.remove(id).catch(() => {});
}

export function ArticleEditor({
  echo,
  onDeleted,
  onClose,
  onStatusChange,
}: ArticleEditorProps) {
  const { t, i18n } = useTranslation();
  const echoId = echo.id ?? "";
  const queryClient = useQueryClient();
  const user = useSession().data?.user;
  const { storage } = useUploadStorage();
  const {
    state,
    status,
    savedAt,
    saving,
    saveError,
    update,
    flushSave,
    applyServerEcho,
    retrySave,
  } = useArticleDraft(echo);

  const { mutateAsync: publishEcho } = usePublishEchoMutation();
  const { mutateAsync: unpublishEcho } = useUnpublishEchoMutation();
  const removeEcho = useDeleteEchoMutation();

  const titleRef = useRef<HTMLTextAreaElement>(null);
  const coverInputRef = useRef<HTMLInputElement>(null);
  const inlineInputRef = useRef<HTMLInputElement>(null);
  const pendingInlineSelectionRef = useRef<EditorSelection | null>(null);
  const uploadAbortRef = useRef<AbortController | null>(null);

  const editor = useMarkdownEditing({
    value: state.content,
    onChange: (content) =>
      update((current) =>
        current.content === content ? current : { ...current, content },
      ),
  });
  const {
    textareaRef: bodyRef,
    captureSelection,
    focusSelection,
    selection,
  } = editor;
  const [uploading, setUploading] = useState<"cover" | "inline" | null>(null);
  const [busy, setBusy] = useState<"publish" | "unpublish" | "delete" | null>(null);
  const [previewOpen, setPreviewOpen] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  useEffect(() => () => uploadAbortRef.current?.abort(), []);

  const authorName =
    user?.nickname || user?.username || echo.authorNickname || echo.authorUsername || "";
  const authorUsername = user?.username || echo.authorUsername || "";
  const avatarFileId = user?.avatarFileId || echo.authorAvatarFileId;
  const avatarUrl = avatarFileId ? api.files.contentURL(avatarFileId) : undefined;

  const cover = state.attachments.find((attachment) => attachment.isCover);

  const savedLabel = saveError
    ? t("articles.studio.saveFailed")
    : saving
      ? t("articles.studio.saving")
      : savedAt
        ? t("articles.studio.savedAgo", {
            time: formatRelativeTime(savedAt, i18n.language),
          })
        : t("articles.studio.notSaved");

  const uploadImages = async (files: File[]): Promise<UploadedArticleImage[]> => {
    if (!files.every(isImageMedia)) {
      toast.info(t("articles.studio.imageOnly"));
      throw new Error("not an image");
    }
    const controller = new AbortController();
    uploadAbortRef.current?.abort();
    uploadAbortRef.current = controller;
    const uploaded: UploadedArticleImage[] = [];
    try {
      const prepared = await prepareImageSources(files, {
        transcoder: wasmHeicTranscoder,
        signal: controller.signal,
      });
      for (const file of prepared) {
        if (controller.signal.aborted) throw new DOMException("Aborted", "AbortError");
        const [result] = await api.files.upload([file], {
          storageId: storage?.id,
          signal: controller.signal,
        });
        if (!result?.id) throw new Error("upload returned no file");
        uploaded.push({
          id: result.id,
          url: result.url,
          version: result.version,
          name: result.name || file.name,
        });
      }
      if (controller.signal.aborted) throw new DOMException("Aborted", "AbortError");
      return uploaded;
    } catch (error) {
      discardFiles(uploaded.map((item) => item.id));
      if (!controller.signal.aborted) {
        toast.error(t("error.title"), t(errorMessageKey(error)));
      }
      throw error;
    } finally {
      if (uploadAbortRef.current === controller) uploadAbortRef.current = null;
    }
  };

  const saveUploadedChange = async () => {
    try {
      await flushSave();
    } catch (error) {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    }
  };

  const handleCoverFile = async (file: File) => {
    if (uploading) return;
    setUploading("cover");
    try {
      const [uploaded] = await uploadImages([file]);
      if (!uploaded) return;
      const url = attachmentUrl(uploaded.id, uploaded.version, uploaded.url);
      update((current) => {
        const referenced = referencedFileIds(current.content);
        const kept = current.attachments
          .filter(
            (attachment) => !(attachment.isCover && !referenced.has(attachment.fileId)),
          )
          .map((attachment) => ({ ...attachment, isCover: false }));
        return {
          ...current,
          attachments: [
            ...kept,
            {
              fileId: uploaded.id,
              position: kept.length,
              isCover: true,
              isImage: true,
              url,
              name: uploaded.name ?? "",
            },
          ],
        };
      });
      await saveUploadedChange();
    } catch {
      // uploadImages already reported the failure.
    } finally {
      setUploading(null);
      if (coverInputRef.current) coverInputRef.current.value = "";
    }
  };

  const removeCover = () => {
    update((current) => {
      const referenced = referencedFileIds(current.content);
      return {
        ...current,
        attachments: current.attachments
          .filter(
            (attachment) => !(attachment.isCover && !referenced.has(attachment.fileId)),
          )
          .map((attachment) => ({ ...attachment, isCover: false })),
      };
    });
    void saveUploadedChange();
  };

  const openInlineImagePicker = () => {
    if (uploading) return;
    captureSelection();
    pendingInlineSelectionRef.current = { ...selection() };
    inlineInputRef.current?.click();
  };

  const handleInlineFiles = async (files: File[], selection: EditorSelection) => {
    if (files.length === 0 || uploading) return;
    setUploading("inline");
    try {
      const uploaded = await uploadImages(files);
      if (uploaded.length === 0) return;
      let target = selection;
      update((current) => {
        const edit = insertArticleImages(
          current,
          selection,
          uploaded,
          t("articles.studio.image"),
        );
        target = edit.selection;
        return edit.state;
      });
      focusSelection(target);
      await saveUploadedChange();
    } catch {
      // uploadImages already reported the failure.
    } finally {
      setUploading(null);
    }
  };

  const toggleTag = (tag: TagRef) => {
    update((current) => {
      const exists = current.tags.some((selected) => selected.id === tag.id);
      return {
        ...current,
        tags: exists
          ? current.tags.filter((selected) => selected.id !== tag.id)
          : [...current.tags, tag],
      };
    });
  };

  const handlePublish = async () => {
    if (uploading) {
      toast.info(t("articles.studio.uploadingWait"));
      return;
    }
    if (!state.title.trim()) {
      toast.info(t("articles.studio.titleRequired"));
      titleRef.current?.focus();
      return;
    }
    if (!state.content.trim()) {
      toast.info(t("articles.studio.contentRequired"));
      bodyRef.current?.focus();
      return;
    }
    setBusy("publish");
    try {
      await flushSave();
      const updated = await publishEcho(echoId);
      applyServerEcho(updated);
      onStatusChange?.("published", echoId);
      toast.success(t("articles.studio.publishedToast"));
    } catch (error) {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    } finally {
      setBusy(null);
    }
  };

  const handleUnpublish = async () => {
    setBusy("unpublish");
    try {
      await flushSave();
      const updated = await unpublishEcho(echoId);
      applyServerEcho(updated);
      onStatusChange?.("draft", echoId);
      toast.success(t("articles.studio.unpublishedToast"));
    } catch (error) {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    } finally {
      setBusy(null);
    }
  };

  const handleDelete = async () => {
    setBusy("delete");
    try {
      await removeEcho.mutateAsync(echoId);
      queryClient.removeQueries({ queryKey: articleEditorKey(echoId) });
      setConfirmDelete(false);
      toast.success(t("articles.studio.deleted"));
      onDeleted();
    } catch (error) {
      setBusy(null);
      setConfirmDelete(false);
      toast.error(t("error.title"), t(errorMessageKey(error)));
    }
  };

  const copyLink = async () => {
    const url = `${window.location.origin}/articles/${echoId}`;
    try {
      await navigator.clipboard.writeText(url);
      toast.success(t("articles.studio.copyLinkDone"));
    } catch (error) {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    }
  };

  const words = countWords(state.content);

  return (
    <div className="article-studio__editor">
      <header className="flex shrink-0 items-center gap-sm border-b border-[var(--border-subtle)] px-lg py-3">
        {onClose ? (
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="shrink-0"
            aria-label={t("nav.back")}
            title={t("nav.back")}
            onClick={onClose}
          >
            <ArrowLeft className="size-4" />
          </Button>
        ) : null}
        <span
          className={
            status === "published"
              ? "hidden shrink-0 border border-[var(--border-subtle)] bg-[var(--bg-muted)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--text-primary)] sm:inline"
              : "hidden shrink-0 border border-[var(--border-subtle)] bg-[var(--bg-muted)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--text-secondary)] sm:inline"
          }
        >
          {t(
            status === "published" ? "articles.studio.published" : "articles.studio.draft",
          )}
        </span>
        <span className="min-w-0 flex-1 truncate text-xs text-[var(--text-muted)]">
          {savedLabel}
        </span>

        <div className="flex shrink-0 items-center gap-1">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setPreviewOpen(true)}
          >
            <Eye className="size-4" />
            <span className="hidden sm:inline">{t("articles.studio.preview")}</span>
          </Button>

          {status === "draft" ? (
            <Button
              type="button"
              variant="primary"
              size="sm"
              disabled={busy !== null || uploading !== null}
              onClick={() => void handlePublish()}
            >
              {busy === "publish" || uploading === "cover"
                ? t("articles.studio.publishing")
                : t("articles.studio.publish")}
            </Button>
          ) : (
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={busy !== null || uploading !== null}
              onClick={() => void handleUnpublish()}
            >
              {busy === "unpublish"
                ? t("articles.studio.unpublishing")
                : t("articles.studio.unpublish")}
            </Button>
          )}

          <Menu>
            <MenuTrigger
              render={
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label={t("articles.studio.more")}
                />
              }
            >
              <MoreHorizontal className="size-4" />
            </MenuTrigger>
            <MenuContent side="bottom" align="end" className="w-44">
              {status === "published" ? (
                <MenuItem onClick={() => void copyLink()}>
                  <Copy className="size-4" />
                  {t("articles.studio.copyLink")}
                </MenuItem>
              ) : null}
              {status === "published" ? <MenuSeparator /> : null}
              <MenuItem tone="danger" onClick={() => setConfirmDelete(true)}>
                <Trash2 className="size-4" />
                {t("articles.studio.delete")}
              </MenuItem>
            </MenuContent>
          </Menu>
        </div>
      </header>

      {saveError ? (
        <div className="flex shrink-0 items-center justify-between gap-sm border-b border-[var(--border-subtle)] bg-[var(--bg-muted)] px-lg py-2 text-xs text-[var(--text-secondary)]">
          <span>{t("articles.studio.saveFailed")}</span>
          <button
            type="button"
            onClick={retrySave}
            className="font-medium text-[var(--accent)] underline underline-offset-2"
          >
            {t("articles.studio.retry")}
          </button>
        </div>
      ) : null}

      <MarkdownToolbar
        editor={editor}
        onInsertImage={openInlineImagePicker}
        imageDisabled={uploading !== null}
      >
        <span className="mx-1 h-4 w-px shrink-0 bg-[var(--border-subtle)]" />

        <TagPicker
          trigger={
            <button
              type="button"
              title={
                state.tags.length > 0
                  ? state.tags.map((tag) => `#${tag.label}`).join(" ")
                  : t("articles.studio.tags")
              }
              aria-label={t("articles.studio.tags")}
              className="inline-flex size-8 shrink-0 items-center justify-center gap-0.5 border-0 bg-transparent text-[var(--text-muted)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
            >
              <span className="text-sm font-medium">#</span>
              {state.tags.length > 0 ? (
                <span className="text-micro font-semibold leading-none text-accent">
                  {state.tags.length}
                </span>
              ) : null}
            </button>
          }
          selected={state.tags}
          onToggle={toggleTag}
          side="bottom"
        />

        <VisibilityMenu
          value={state.visibility}
          onChange={(next: Visibility) =>
            update((current) => ({ ...current, visibility: next }))
          }
        />

        <input
          ref={inlineInputRef}
          type="file"
          accept={IMAGE_ACCEPT}
          multiple
          disabled={uploading !== null}
          aria-label={t("articles.studio.insertImage")}
          className="hidden"
          onChange={(event) => {
            const files = Array.from(event.target.files ?? []);
            event.target.value = "";
            const range = pendingInlineSelectionRef.current ?? selection();
            pendingInlineSelectionRef.current = null;
            if (files.length > 0) void handleInlineFiles(files, range);
          }}
        />

        <span className="ms-auto shrink-0 px-sm text-xs text-[var(--text-muted)]">
          {t("articles.studio.wordCount", { count: words })}
        </span>
      </MarkdownToolbar>

      <div className="article-studio__scroll">
        <div className="relative aspect-[5/2] w-full border-b border-[var(--border-subtle)] bg-[var(--bg-muted)]">
          {cover ? (
            <>
              <img src={cover.url} alt="" className="h-full w-full object-cover" />
              <div className="absolute end-3 top-3 flex gap-1">
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  disabled={uploading !== null}
                  onClick={() => coverInputRef.current?.click()}
                >
                  {uploading === "cover"
                    ? t("articles.studio.uploading")
                    : t("articles.studio.changeCover")}
                </Button>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  disabled={uploading !== null}
                  onClick={removeCover}
                >
                  {t("articles.studio.removeCover")}
                </Button>
              </div>
            </>
          ) : (
            <button
              type="button"
              disabled={uploading !== null}
              onClick={() => coverInputRef.current?.click()}
              className="flex h-full w-full flex-col items-center justify-center gap-2 text-[var(--text-muted)] transition-colors hover:bg-[var(--bg-hover)] disabled:opacity-60"
            >
              <span className="flex size-11 items-center justify-center rounded-full bg-[var(--text-muted)] text-[var(--bg-surface)]">
                <ImagePlus className="size-5" />
              </span>
              <span className="px-4 text-center text-xs">
                {uploading === "cover"
                  ? t("articles.studio.uploading")
                  : t("articles.studio.coverHint")}
              </span>
            </button>
          )}
          <input
            ref={coverInputRef}
            type="file"
            accept={IMAGE_ACCEPT}
            disabled={uploading !== null}
            aria-label={t("articles.studio.changeCover")}
            className="hidden"
            onChange={(event) => {
              const file = event.target.files?.[0];
              event.target.value = "";
              if (file) void handleCoverFile(file);
            }}
          />
        </div>

        <div className="mx-auto w-full max-w-[44rem] px-6 py-8 md:px-10 md:py-10">
          <textarea
            ref={titleRef}
            rows={1}
            value={state.title}
            placeholder={t("articles.studio.titlePlaceholder")}
            aria-label={t("articles.studio.titlePlaceholder")}
            onChange={(event) =>
              update((current) => ({ ...current, title: event.target.value }))
            }
            onBlur={() => void flushSave().catch(() => {})}
            className="field-sizing-content w-full resize-none border-0 bg-transparent p-0 text-[2rem] font-bold leading-tight tracking-tight text-[var(--text-primary)] outline-none placeholder:text-[var(--text-muted)]"
          />

          <div className="mt-4 flex items-center gap-2">
            <Avatar
              src={avatarUrl}
              name={authorName}
              fallback={authorName.slice(0, 1).toUpperCase()}
              className="size-8"
            />
            <span className="truncate text-sm font-medium text-[var(--text-primary)]">
              {authorName}
            </span>
            {authorUsername ? (
              <span className="truncate text-sm text-[var(--text-muted)]">
                @{authorUsername}
              </span>
            ) : null}
          </div>

          {state.tags.length > 0 ? (
            <div className="mt-3 flex flex-wrap gap-1.5">
              {state.tags.map((tag) => (
                <button
                  key={tag.id}
                  type="button"
                  title={t("articles.studio.tags")}
                  onClick={() => toggleTag(tag)}
                  className="border border-[var(--border-subtle)] px-1.5 py-0.5 text-xs text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]"
                >
                  #{tag.label}
                </button>
              ))}
            </div>
          ) : null}

          <textarea
            ref={bodyRef}
            value={state.content}
            placeholder={t("articles.studio.contentPlaceholder")}
            aria-label={t("articles.studio.contentPlaceholder")}
            onChange={(event) => {
              captureSelection();
              const value = event.target.value;
              update((current) =>
                current.content === value ? current : { ...current, content: value },
              );
            }}
            onSelect={captureSelection}
            onClick={captureSelection}
            onKeyUp={captureSelection}
            onBlur={() => void flushSave().catch(() => {})}
            className="field-sizing-content mt-6 min-h-[24rem] w-full resize-none border-0 bg-transparent p-0 text-[15px] leading-7 text-[var(--text-primary)] outline-none placeholder:text-[var(--text-muted)]"
          />
        </div>
      </div>

      <ArticlePreviewDialog
        open={previewOpen}
        onOpenChange={setPreviewOpen}
        state={state}
        author={{
          name: authorName,
          username: authorUsername,
          avatarUrl,
        }}
      />

      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title={t("articles.studio.deleteTitle")}
        description={t("articles.studio.deleteDescription")}
        cancelLabel={t("articles.studio.cancel")}
        confirmLabel={t("articles.studio.confirmDelete")}
        tone="danger"
        pending={busy === "delete"}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
}
