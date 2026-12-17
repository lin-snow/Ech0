import { useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { Button } from "@ech0/ui/button";
import {
  Dialog,
  DialogBackdrop,
  DialogPopup,
  DialogPortal,
  DialogTitle,
} from "@ech0/ui/dialog";
import { Menu, MenuContent, MenuItem, MenuSeparator, MenuTrigger } from "@ech0/ui/menu";
import { ArrowLeft, Copy, MoreHorizontal, Plus, Trash2 } from "lucide-react";
import { useState, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import type { EchoView } from "@/entities/echo";
import {
  echoKeys,
  echoListQuery,
  useDeleteEchoMutation,
} from "@/entities/echo";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { formatRelativeTime } from "@/lib/date";
import { toast } from "@/lib/toast";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { articleEditorKey, articleEditorQuery } from "../api";
import { ArticleEditor } from "./ArticleEditor";

const publishedQuery = echoListQuery({ kind: "article", status: "published" });
const draftsQuery = echoListQuery({ kind: "article", status: "draft", mine: true });

const PHONE_QUERY = "(width < 640px)";

function subscribePhone(onChange: () => void) {
  const query = window.matchMedia(PHONE_QUERY);
  query.addEventListener("change", onChange);
  return () => query.removeEventListener("change", onChange);
}

function getPhoneSnapshot() {
  return window.matchMedia(PHONE_QUERY).matches;
}

function usePhoneLayout() {
  return useSyncExternalStore(subscribePhone, getPhoneSnapshot, () => false);
}

export interface ArticleStudioProps {
  /** An article chosen from its card or detail page. */
  initialArticleId?: string;
}

function EditorSheetBar({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  return (
    <header className="article-studio__sheet-bar flex shrink-0 items-center border-b border-[var(--border-subtle)]">
      <Button
        type="button"
        variant="ghost"
        size="icon"
        aria-label={t("nav.back")}
        title={t("nav.back")}
        onClick={onClose}
      >
        <ArrowLeft className="size-4" />
      </Button>
    </header>
  );
}

export function ArticleStudio({ initialArticleId }: ArticleStudioProps = {}) {
  const isPhone = usePhoneLayout();
  const { t, i18n } = useTranslation();
  const queryClient = useQueryClient();

  const [tabChoice, setTabChoice] = useState<"drafts" | "published" | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(initialArticleId ?? null);
  const [mobileEditorOpen, setMobileEditorOpen] = useState(Boolean(initialArticleId));
  const [creating, setCreating] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<string | null>(null);

  const drafts = useInfiniteQuery(draftsQuery);
  const published = useInfiniteQuery(publishedQuery);
  const draftItems = drafts.data?.pages.flatMap((page) => page.items) ?? [];
  const publishedItems = published.data?.pages.flatMap((page) => page.items) ?? [];
  const defaultTab =
    !drafts.isPending && draftItems.length === 0 && publishedItems.length > 0
      ? "published"
      : "drafts";
  const initialIsDraft = draftItems.some((item) => item.id === initialArticleId);
  const initialIsPublished = publishedItems.some((item) => item.id === initialArticleId);
  const tab =
    tabChoice ??
    (initialIsDraft ? "drafts" : initialIsPublished ? "published" : defaultTab);
  const active = tab === "drafts" ? drafts : published;
  const items = tab === "drafts" ? draftItems : publishedItems;
  const activeId = selectedId ?? (isPhone ? null : (items[0]?.id ?? null));

  const removeEcho = useDeleteEchoMutation();

  const editor = useQuery({
    ...articleEditorQuery(activeId ?? ""),
    enabled: Boolean(activeId),
  });

  const createArticle = async () => {
    if (creating) return;
    setCreating(true);
    try {
      const created = await api.echoes.create({
        kind: "article",
        title: "",
        content: "",
        visibility: "public",
        attachments: [],
        tagIds: [],
      });
      if (!created.id) throw new Error("created article has no id");
      queryClient.setQueryData(articleEditorKey(created.id), created);
      setSelectedId(created.id);
      setMobileEditorOpen(true);
      setTabChoice("drafts");
      await queryClient.invalidateQueries({ queryKey: echoKeys.lists() });
    } catch (error) {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    } finally {
      setCreating(false);
    }
  };

  const confirmListDelete = async () => {
    if (!deleteTarget) return;
    const id = deleteTarget;
    try {
      await removeEcho.mutateAsync(id);
      queryClient.removeQueries({ queryKey: articleEditorKey(id) });
      if (activeId === id) {
        setSelectedId(null);
        setMobileEditorOpen(false);
      }
      setDeleteTarget(null);
      toast.success(t("articles.studio.deleted"));
    } catch (error) {
      setDeleteTarget(null);
      toast.error(t("error.title"), t(errorMessageKey(error)));
    }
  };

  const copyArticleLink = async (id: string) => {
    try {
      await navigator.clipboard.writeText(`${window.location.origin}/articles/${id}`);
      toast.success(t("articles.studio.copyLinkDone"));
    } catch (error) {
      toast.error(t("error.title"), t(errorMessageKey(error)));
    }
  };

  const renderRow = (echo: EchoView) => {
    const title = echo.title?.trim() ?? "";
    const isDraft = echo.status === "draft";
    const excerpt = title ? echo.excerpt : "";
    const time = formatRelativeTime(
      echo.updateTime || echo.createTime || "",
      i18n.language,
    );
    return (
      <div
        key={echo.id}
        data-selected={echo.id === activeId}
        className="article-studio__row flex items-start gap-1 px-0 py-3 transition-colors sm:px-2"
      >
        <button
          type="button"
          onClick={() => {
            setSelectedId(echo.id);
            setMobileEditorOpen(true);
          }}
          className="min-w-0 flex-1 text-start"
        >
          <span
            className={
              title
                ? "block truncate text-sm font-medium leading-snug text-[var(--text-primary)]"
                : "block truncate text-sm leading-snug text-[var(--text-muted)]"
            }
          >
            {title || t("articles.studio.needsTitle")}
          </span>
          {excerpt ? (
            <span className="mt-1 block truncate text-xs leading-relaxed text-[var(--text-muted)]">
              {excerpt}
            </span>
          ) : null}
          <span className="mt-1.5 block text-[11px] leading-none text-[var(--text-muted)]">
            {time}
          </span>
        </button>

        <Menu>
          <MenuTrigger
            render={
              <button
                type="button"
                aria-label={t("articles.studio.more")}
                className="-mt-1.5 inline-flex size-8 shrink-0 items-center justify-center rounded-full border-0 bg-transparent text-[var(--text-muted)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              />
            }
          >
            <MoreHorizontal className="size-4" />
          </MenuTrigger>
          <MenuContent side="bottom" align="end" className="w-44">
            {!isDraft ? (
              <MenuItem onClick={() => void copyArticleLink(echo.id)}>
                <Copy className="size-4" />
                {t("articles.studio.copyLink")}
              </MenuItem>
            ) : null}
            {!isDraft ? <MenuSeparator /> : null}
            <MenuItem tone="danger" onClick={() => setDeleteTarget(echo.id)}>
              <Trash2 className="size-4" />
              {t("articles.studio.delete")}
            </MenuItem>
          </MenuContent>
        </Menu>
      </div>
    );
  };

  const renderEditor = (onClose?: () => void) => {
    if (!activeId) {
      return (
        <div className="flex flex-1 flex-col items-center justify-center gap-3 px-6 py-16 text-center">
          <p className="max-w-[20rem] text-sm text-[var(--text-muted)]">
            {t("articles.studio.createHint")}
          </p>
          <Button
            type="button"
            variant="primary"
            disabled={creating}
            onClick={() => void createArticle()}
          >
            <Plus className="size-4" />
            {creating ? t("common.loading") : t("articles.studio.create")}
          </Button>
        </div>
      );
    }

    if (editor.isPending) {
      return (
        <>
          {onClose ? <EditorSheetBar onClose={onClose} /> : null}
          <div className="flex-1 animate-pulse space-y-4 p-8">
            <div className="h-4 w-1/4 bg-[var(--bg-muted)]" />
            <div className="h-10 w-3/4 bg-[var(--bg-muted)]" />
            <div className="h-48 w-full bg-[var(--bg-muted)]" />
          </div>
        </>
      );
    }

    if (editor.isError || !editor.data) {
      return (
        <>
          {onClose ? <EditorSheetBar onClose={onClose} /> : null}
          <div className="flex flex-1 flex-col items-center justify-center gap-3 px-6 py-16 text-center">
            <p className="text-sm font-medium text-[var(--text-primary)]">
              {t("articles.studio.failedLoad")}
            </p>
            <p className="text-xs text-[var(--text-muted)]">
              {t("articles.studio.loadErrorDescription")}
            </p>
            <button
              type="button"
              className="border border-[var(--border-subtle)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
              onClick={() => void editor.refetch()}
            >
              {t("error.retry")}
            </button>
          </div>
        </>
      );
    }

    return (
      <ArticleEditor
        key={editor.data.id ?? activeId}
        echo={editor.data}
        onClose={onClose}
        onDeleted={() => {
          setSelectedId(null);
          setMobileEditorOpen(false);
        }}
        onStatusChange={(nextStatus, id) => {
          setTabChoice(nextStatus === "published" ? "published" : "drafts");
          setSelectedId(id);
        }}
      />
    );
  };

  return (
    <div className="article-studio">
      <aside className="article-studio__list">
        <div className="flex shrink-0 items-center justify-between px-0 pt-1 pb-3 sm:px-4 sm:pt-4">
          <h1 className="text-lg font-semibold tracking-tight text-[var(--text-primary)]">
            {t("articles.title")}
          </h1>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t("articles.studio.newArticle")}
            title={t("articles.studio.newArticle")}
            disabled={creating}
            onClick={() => void createArticle()}
            className="rounded-full bg-[var(--bg-muted)] text-[var(--text-primary)] hover:bg-[var(--bg-hover)]"
          >
            <Plus className="size-4" />
          </Button>
        </div>

        <div
          role="tablist"
          aria-label={t("articles.title")}
          className="mx-0 mb-2 grid shrink-0 grid-cols-2 gap-1 rounded-xl bg-[var(--bg-muted)] p-1 sm:mx-4"
        >
          {(["drafts", "published"] as const).map((key) => (
            <button
              key={key}
              type="button"
              role="tab"
              aria-selected={tab === key}
              onClick={() => {
                setTabChoice(key);
                setSelectedId(null);
                setMobileEditorOpen(false);
              }}
              className={`rounded-[0.5rem] px-3 py-2 text-xs font-medium transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ink ${
                tab === key
                  ? "bg-[var(--bg-surface)] text-[var(--text-primary)]"
                  : "text-[var(--text-muted)] hover:text-[var(--text-primary)]"
              }`}
            >
              {t(key === "drafts" ? "articles.draftsTab" : "articles.publishedTab")}
            </button>
          ))}
        </div>

        <div className="article-studio__list-scroll" aria-busy={active.isPending}>
          {active.isPending ? (
            <div className="space-y-1 px-0 sm:px-2">
              {[0, 1, 2].map((item) => (
                <div key={item} className="animate-pulse space-y-2 px-0 py-3 sm:px-2">
                  <div className="h-3.5 w-3/4 bg-[var(--bg-muted)]" />
                  <div className="h-3 w-1/2 bg-[var(--bg-muted)]" />
                </div>
              ))}
            </div>
          ) : active.isError ? (
            <div className="px-4 py-12 text-center text-xs text-[var(--text-muted)]">
              <p>{t("error.description")}</p>
              <button
                type="button"
                className="mt-3 rounded-full bg-[var(--bg-muted)] px-4 py-2 text-xs font-medium text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-hover)]"
                onClick={() => void active.refetch()}
              >
                {t("error.retry")}
              </button>
            </div>
          ) : items.length === 0 ? (
            <p className="px-4 py-12 text-center text-xs text-[var(--text-muted)]">
              {t("articles.studio.emptyList")}
            </p>
          ) : (
            <div className="flex flex-col gap-1 px-0 pb-2 sm:px-2">
              {items.map(renderRow)}
            </div>
          )}

          {active.hasNextPage ? (
            <div className="px-4 pt-2 pb-4 text-center">
              <button
                type="button"
                disabled={active.isFetchingNextPage}
                onClick={() => void active.fetchNextPage()}
                className="rounded-full bg-[var(--bg-muted)] px-4 py-2 text-xs font-medium text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-hover)] disabled:opacity-50"
              >
                {active.isFetchingNextPage
                  ? t("common.loading")
                  : t("articles.studio.loadMore")}
              </button>
            </div>
          ) : null}
        </div>
      </aside>

      {isPhone ? (
        <Dialog
          open={isPhone && mobileEditorOpen && Boolean(activeId)}
          onOpenChange={(open) => {
            if (!open) setMobileEditorOpen(false);
          }}
        >
          <DialogPortal>
            <DialogBackdrop />
            <DialogPopup className="article-editor-dialog top-0 left-0 h-dvh max-h-none w-screen max-w-none translate-x-0 translate-y-0 gap-0 overflow-hidden rounded-none border-0 bg-page p-0 text-ink shadow-none">
              <DialogTitle className="sr-only">
                {t("articles.studio.editorTitle")}
              </DialogTitle>
              {activeId
                ? renderEditor(() => {
                    setMobileEditorOpen(false);
                  })
                : null}
            </DialogPopup>
          </DialogPortal>
        </Dialog>
      ) : (
        <section
          className="article-studio__editor"
          aria-busy={Boolean(activeId) && editor.isPending}
        >
          {renderEditor()}
        </section>
      )}

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null);
        }}
        title={t("articles.studio.deleteTitle")}
        description={t("articles.studio.deleteDescription")}
        cancelLabel={t("articles.studio.cancel")}
        confirmLabel={t("articles.studio.confirmDelete")}
        tone="danger"
        pending={removeEcho.isPending}
        onConfirm={() => void confirmListDelete()}
      />
    </div>
  );
}
