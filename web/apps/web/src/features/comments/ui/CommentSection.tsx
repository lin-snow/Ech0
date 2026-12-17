import type { Comment } from "@ech0/api-client";
import { useQuery } from "@tanstack/react-query";
import { Button } from "@ech0/ui/button";
import { ArrowUp, ChevronDown, Loader2, MessageCircle } from "lucide-react";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api/client";
import { errorMessageKey } from "@/api/errors";
import { useSession } from "@/api/session";
import {
  COMMENT_REPLY_PREVIEW,
  buildCommentThread,
  countVisibleComments,
} from "@/entities/comment";
import { isAdministrator } from "@/lib/auth";
import { Avatar } from "@/shared/ui/Avatar";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { commentThreadQuery, useDeleteComment } from "../api";
import { CommentComposerDialog, type ComposerTarget } from "./CommentComposerDialog";
import { CommentItem } from "./CommentItem";

export interface CommentSectionProps {
  echoId: string;
  initialCount: number;
}

/**
 * A hairline from under one comment avatar down to the next item in the thread.
 * The root line bends into the first reply's avatar; replies share a column, so
 * their line runs straight to the next reply's crown.
 */
function ThreadConnector({ className }: { className: string }) {
  return (
    <span aria-hidden="true" className={`pointer-events-none absolute ${className}`} />
  );
}

/**
 * The public thread under an Echo: one composer, two-level replies, a
 * two-reply preview with an explicit expander, tombstones, and admin delete.
 * Comment data is not cached in the Echo entity; this section owns its key.
 */
export function CommentSection({ echoId, initialCount }: CommentSectionProps) {
  const { t } = useTranslation();
  const sessionQuery = useSession();
  const sessionUser = sessionQuery.data?.user;
  const isAdmin = isAdministrator(sessionQuery.data);
  const threadQuery = useQuery(commentThreadQuery(echoId));
  const remove = useDeleteComment(echoId);

  const [composerOpen, setComposerOpen] = useState(false);
  const [target, setTarget] = useState<ComposerTarget | null>(null);
  const [expandedRoots, setExpandedRoots] = useState<Set<string>>(() => new Set());
  const [deleting, setDeleting] = useState<Comment | null>(null);

  const threads = useMemo(() => buildCommentThread(threadQuery.data ?? []), [threadQuery.data]);
  const visibleCount = useMemo(() => countVisibleComments(threads), [threads]);
  const totalCount = threadQuery.data ? visibleCount : initialCount;

  const expandRoot = (rootId: string) => {
    if (!rootId) return;
    setExpandedRoots((current) => {
      if (current.has(rootId)) return current;
      const next = new Set(current);
      next.add(rootId);
      return next;
    });
  };

  const openComposer = (nextTarget: ComposerTarget | null) => {
    setTarget(nextTarget);
    setComposerOpen(true);
  };

  const handleReply = (comment: Comment, rootId: string) => {
    const parentId = comment.id ?? "";
    if (!parentId) return;
    openComposer({
      parentId,
      rootId,
      authorName: comment.authorName?.trim() || t("comments.anonymous"),
    });
  };

  const confirmDelete = () => {
    if (!deleting?.id) return;
    remove.mutate(deleting.id, {
      onSettled: () => setDeleting(null),
    });
  };

  let body: React.ReactNode;
  if (threadQuery.isPending) {
    body = (
      <div className="mt-lg space-y-md" aria-busy="true" aria-live="polite">
        {[0, 1].map((item) => (
          <div key={item} className="flex gap-md">
            <div className="size-9 shrink-0 animate-pulse bg-soft motion-reduce:animate-none" />
            <div className="min-w-0 flex-1 space-y-xs">
              <div className="h-3 w-24 animate-pulse bg-soft motion-reduce:animate-none" />
              <div className="h-3 w-3/4 animate-pulse bg-soft motion-reduce:animate-none" />
            </div>
          </div>
        ))}
        <span className="sr-only">{t("comments.loading")}</span>
      </div>
    );
  } else if (threadQuery.isError && !threadQuery.data) {
    body = (
      <div className="mt-lg border border-line bg-soft p-md">
        <p className="text-compact font-medium text-ink">{t("comments.loadError")}</p>
        <p className="mt-2xs text-meta text-muted">{t(errorMessageKey(threadQuery.error))}</p>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="mt-sm"
          disabled={threadQuery.isFetching}
          onClick={() => void threadQuery.refetch()}
        >
          {threadQuery.isFetching ? (
            <Loader2
              size={14}
              className="animate-spin motion-reduce:animate-none"
              aria-hidden="true"
            />
          ) : null}
          {t("common.retry")}
        </Button>
      </div>
    );
  } else if (threads.length === 0) {
    body = (
      <div className="mt-lg flex flex-col items-center gap-xs rounded-media border border-dashed border-line px-lg py-xl text-center">
        <MessageCircle size={18} className="text-muted" aria-hidden="true" />
        <p className="text-compact text-muted">{t("comments.empty")}</p>
      </div>
    );
  } else {
    body = (
      <div className="mt-lg">
        {threads.map((thread) => {
          const rootId = thread.root.id ?? "";
          const expanded = expandedRoots.has(rootId);
          const preview = expanded
            ? thread.replies
            : thread.replies.slice(0, COMMENT_REPLY_PREVIEW);
          const hiddenCount = thread.replies.length - preview.length;

          return (
            <article key={rootId} className="py-lg">
              <div className="relative">
                <CommentItem
                  comment={thread.root}
                  isAdmin={isAdmin}
                  onReply={(comment) => handleReply(comment, rootId)}
                  onDelete={isAdmin ? (comment) => setDeleting(comment) : undefined}
                />
                {thread.replies.length > 0 && thread.root.deleted !== true ? (
                  <ThreadConnector className="-bottom-[28.5px] left-[17.5px] top-[42px] w-[30.5px] rounded-bl-[12px] border-b border-l border-line" />
                ) : null}
              </div>

              {thread.replies.length > 0 ? (
                <div className="mt-md pl-12">
                  <div className="space-y-md">
                    {preview.map((reply, index) => {
                      const isLast = index === preview.length - 1;
                      const showExpanderConnector = isLast && hiddenCount > 0;
                      const showReplyConnector = !isLast;
                      return (
                        <div key={reply.comment.id ?? ""} className="relative">
                          <CommentItem
                            comment={reply.comment}
                            nested
                            replyToName={reply.replyToName}
                            isAdmin={isAdmin}
                            onReply={(comment) => handleReply(comment, rootId)}
                            onDelete={isAdmin ? (comment) => setDeleting(comment) : undefined}
                          />
                          {showReplyConnector ? (
                            <ThreadConnector className="-bottom-md left-[15.5px] top-[38px] w-px border-l border-line" />
                          ) : showExpanderConnector ? (
                            <ThreadConnector className="-bottom-[24.5px] left-[15.5px] top-[38px] w-[28.5px] rounded-bl-[12px] border-b border-l border-line" />
                          ) : null}
                        </div>
                      );
                    })}
                  </div>
                  {hiddenCount > 0 ? (
                    <button
                      type="button"
                      onClick={() => expandRoot(rootId)}
                      aria-expanded="false"
                      className="ms-10 mt-md -me-2 inline-flex items-center gap-xs rounded-full px-xs py-2xs text-meta text-muted transition-colors hover:bg-hover hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
                    >
                      <span
                        aria-hidden="true"
                        className="flex size-5 shrink-0 items-center justify-center rounded-full border border-line"
                      >
                        <ChevronDown size={12} aria-hidden="true" />
                      </span>
                      {t("comments.thread.more", { count: hiddenCount })}
                    </button>
                  ) : null}
                </div>
              ) : null}
            </article>
          );
        })}
      </div>
    );
  }

  return (
    <section id="comments" aria-labelledby="comments-heading" className="mt-xl scroll-mt-24 pt-lg">
      <div className="flex items-baseline gap-xs">
        <h2 id="comments-heading" className="text-compact font-medium text-ink">
          {t("comments.title")}
        </h2>
        <span className="text-meta text-muted tabular-nums" aria-hidden="true">
          {totalCount}
        </span>
        <span className="sr-only">{t("comments.count", { count: totalCount })}</span>
      </div>

      <button
        type="button"
        onClick={() => openComposer(null)}
        aria-haspopup="dialog"
        aria-label={t("comments.write")}
        className="group mt-md flex w-full items-center gap-sm rounded-full bg-soft py-1 pe-1 ps-sm text-left transition-colors hover:bg-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
      >
        {sessionUser ? (
          <Avatar
            src={
              sessionUser.avatarFileId ? api.files.contentURL(sessionUser.avatarFileId) : undefined
            }
            className="size-8 shrink-0"
          />
        ) : (
          <span
            aria-hidden="true"
            className="flex size-8 shrink-0 items-center justify-center rounded-full bg-surface text-muted"
          >
            <MessageCircle size={15} strokeWidth={1.75} />
          </span>
        )}
        <span className="min-w-0 flex-1 truncate text-compact text-muted transition-colors group-hover:text-ink-2">
          {t("comments.placeholder")}
        </span>
        <span
          aria-hidden="true"
          className="flex size-9 shrink-0 items-center justify-center rounded-full bg-accent text-on-accent transition-colors group-hover:bg-accent-strong"
        >
          <ArrowUp size={16} strokeWidth={2} />
        </span>
      </button>

      {body}

      {composerOpen ? (
        <CommentComposerDialog
          echoId={echoId}
          target={target}
          onClearTarget={() => setTarget(null)}
          onClose={() => {
            setComposerOpen(false);
            setTarget(null);
          }}
          onSubmitted={(rootId) => {
            if (rootId) expandRoot(rootId);
          }}
        />
      ) : null}

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open && !remove.isPending) setDeleting(null);
        }}
        title={t("comments.delete.title")}
        description={
          deleting
            ? t("comments.delete.description", {
                name: deleting.authorName?.trim() || t("comments.anonymous"),
              })
            : undefined
        }
        cancelLabel={t("common.cancel")}
        confirmLabel={
          remove.isPending ? t("comments.delete.deleting") : t("comments.delete.confirm")
        }
        tone="danger"
        pending={remove.isPending}
        onConfirm={confirmDelete}
      />
    </section>
  );
}
