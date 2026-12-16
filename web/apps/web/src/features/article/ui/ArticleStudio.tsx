import { useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { Button } from "@ech0/ui/button";
import { Menu, MenuContent, MenuItem, MenuSeparator, MenuTrigger } from "@ech0/ui/menu";
import { Copy, MoreHorizontal, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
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

export interface ArticleStudioProps {
  /** An article chosen from its card or detail page. */
  initialArticleId?: string;
}

export function ArticleStudio({ initialArticleId }: ArticleStudioProps = {}) {
  const { t, i18n } = useTranslation();
  const queryClient = useQueryClient();

  const [tabChoice, setTabChoice] = useState<"drafts" | "published" | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(initialArticleId ?? null);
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
  const activeId = selectedId ?? items[0]?.id ?? null;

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
      if (activeId === id) setSelectedId(null);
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
        className="article-studio__row flex items-start gap-1 border-b border-[var(--border-subtle)] px-4 py-3 transition-colors hover:bg-[var(--bg-hover)]"
      >
        <button
          type="button"
          onClick={() => setSelectedId(echo.id)}
          className="min-w-0 flex-1 text-start"
        >
          <span className="flex items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
            <span className="shrink-0 border border-[var(--border-subtle)] bg-[var(--bg-muted)] px-1 py-0.5 font-medium text-[var(--text-secondary)]">
              {t(isDraft ? "articles.studio.draft" : "articles.studio.published")}
            </span>
            <span>·</span>
            <span className="truncate">{time}</span>
          </span>
          <span
            className={
              title
                ? "mt-1 block truncate text-sm font-medium text-[var(--text-primary)]"
                : "mt-1 block truncate text-sm text-[var(--text-muted)]"
            }
          >
            {title || t("articles.studio.needsTitle")}
          </span>
          {excerpt ? (
            <span className="mt-0.5 block truncate text-xs text-[var(--text-muted)]">
              {excerpt}
            </span>
          ) : null}
        </button>

        <Menu>
          <MenuTrigger
            render={
              <button
                type="button"
                aria-label={t("articles.studio.more")}
                className="inline-flex size-7 shrink-0 items-center justify-center border-0 bg-transparent text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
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

  return (
    <div className="article-studio">
      <aside className="article-studio__list">
        <div className="flex shrink-0 items-center justify-between border-b border-[var(--border-subtle)] px-4 py-3">
          <h1 className="text-base font-semibold tracking-tight text-[var(--text-primary)]">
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
          >
            <Plus className="size-4" />
          </Button>
        </div>

        <div
          role="tablist"
          aria-label={t("articles.title")}
          className="grid shrink-0 grid-cols-2 border-b border-[var(--border-subtle)]"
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
              }}
              className={`border-b-2 py-2.5 text-xs font-medium transition-colors ${
                tab === key
                  ? "border-[var(--accent)] text-[var(--text-primary)]"
                  : "border-transparent text-[var(--text-muted)] hover:text-[var(--text-primary)]"
              }`}
            >
              {t(key === "drafts" ? "articles.draftsTab" : "articles.publishedTab")}
            </button>
          ))}
        </div>

        <div className="article-studio__list-scroll" aria-busy={active.isPending}>
          {active.isPending ? (
            <div className="space-y-4 p-4">
              {[0, 1, 2].map((item) => (
                <div key={item} className="animate-pulse space-y-2">
                  <div className="h-2.5 w-1/2 bg-[var(--bg-muted)]" />
                  <div className="h-3.5 w-4/5 bg-[var(--bg-muted)]" />
                </div>
              ))}
            </div>
          ) : active.isError ? (
            <div className="px-4 py-10 text-center text-xs text-[var(--text-muted)]">
              <p>{t("error.description")}</p>
              <button
                type="button"
                className="mt-3 border border-[var(--border-subtle)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)]"
                onClick={() => void active.refetch()}
              >
                {t("error.retry")}
              </button>
            </div>
          ) : items.length === 0 ? (
            <p className="px-4 py-10 text-center text-xs text-[var(--text-muted)]">
              {t("articles.studio.emptyList")}
            </p>
          ) : (
            items.map(renderRow)
          )}

          {active.hasNextPage ? (
            <div className="p-3 text-center">
              <button
                type="button"
                disabled={active.isFetchingNextPage}
                onClick={() => void active.fetchNextPage()}
                className="border border-[var(--border-subtle)] px-3 py-1.5 text-xs font-medium text-[var(--text-primary)] hover:border-[var(--border-strong)] disabled:opacity-50"
              >
                {active.isFetchingNextPage
                  ? t("common.loading")
                  : t("articles.studio.loadMore")}
              </button>
            </div>
          ) : null}
        </div>
      </aside>

      <section
        className="article-studio__editor"
        aria-busy={Boolean(activeId) && editor.isPending}
      >
        {!activeId ? (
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
        ) : editor.isPending ? (
          <div className="animate-pulse space-y-4 p-8">
            <div className="h-4 w-1/4 bg-[var(--bg-muted)]" />
            <div className="h-10 w-3/4 bg-[var(--bg-muted)]" />
            <div className="h-48 w-full bg-[var(--bg-muted)]" />
          </div>
        ) : editor.isError || !editor.data ? (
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
        ) : (
          <ArticleEditor
            key={editor.data.id ?? activeId}
            echo={editor.data}
            onDeleted={() => setSelectedId(null)}
            onStatusChange={(nextStatus, id) => {
              setTabChoice(nextStatus === "published" ? "published" : "drafts");
              setSelectedId(id);
            }}
          />
        )}
      </section>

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
