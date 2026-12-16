import type { Comment } from "@ech0/api-client";

export const COMMENT_REPLY_PREVIEW = 2;

export interface CommentThreadReply {
  comment: Comment;
  rootId: string;
  replyToName?: string;
}

export interface CommentThread {
  root: Comment;
  replies: CommentThreadReply[];
}

function createdAt(comment: Comment): number {
  const value = comment.createTime ? Date.parse(comment.createTime) : Number.NaN;
  return Number.isFinite(value) ? value : 0;
}

function compareComments(a: Comment, b: Comment): number {
  const delta = createdAt(a) - createdAt(b);
  if (delta !== 0) return delta;
  return (a.id ?? "").localeCompare(b.id ?? "");
}

function resolveRootId(comment: Comment, byId: Map<string, Comment>): string {
  const path: string[] = [];
  const visited = new Map<string, number>();
  let current: Comment | undefined = comment;

  while (current?.id) {
    const id = current.id;
    const loopAt = visited.get(id);
    if (loopAt !== undefined) {
      return [...path.slice(loopAt)].sort()[0] ?? id;
    }
    visited.set(id, path.length);
    path.push(id);

    const parentId: string = current.parentId ?? "";
    const parent: Comment | undefined = parentId ? byId.get(parentId) : undefined;
    if (!parent?.id) return id;
    current = parent;
  }

  return comment.id ?? "";
}

export function buildCommentThread(comments: readonly Comment[]): CommentThread[] {
  const byId = new Map<string, Comment>();
  for (const comment of comments) {
    if (comment.id) byId.set(comment.id, comment);
  }

  const rootById = new Map<string, string>();
  for (const comment of byId.values()) {
    const id = comment.id ?? "";
    rootById.set(id, resolveRootId(comment, byId));
  }

  const threads = new Map<string, CommentThread>();
  for (const comment of byId.values()) {
    const id = comment.id ?? "";
    if (rootById.get(id) === id) threads.set(id, { root: comment, replies: [] });
  }

  for (const comment of byId.values()) {
    const id = comment.id ?? "";
    const rootId = rootById.get(id) ?? id;
    if (rootId === id) continue;
    const thread = threads.get(rootId);
    if (!thread) continue;

    const parent = comment.parentId ? byId.get(comment.parentId) : undefined;
    const replyToName =
      parent && parent.id !== thread.root.id && !parent.deleted
        ? parent.authorName || undefined
        : undefined;

    thread.replies.push({ comment, rootId: thread.root.id ?? "", replyToName });
  }

  return [...threads.values()]
    .map((thread) => {
      thread.replies.sort((a, b) => compareComments(a.comment, b.comment));
      return thread;
    })
    .sort((a, b) => compareComments(a.root, b.root));
}

export function flattenCommentThreads(threads: readonly CommentThread[]): Comment[] {
  const result: Comment[] = [];
  for (const thread of threads) {
    result.push(thread.root);
    for (const reply of thread.replies) result.push(reply.comment);
  }
  return result;
}

export function countVisibleComments(threads: readonly CommentThread[]): number {
  return threads.reduce((count, thread) => count + 1 + thread.replies.length, 0);
}
