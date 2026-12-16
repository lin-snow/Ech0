import type { Echo } from "@ech0/api-client";
import { api } from "@/api/client";
import { referencedFileIds, resolveFileReferences } from "@/lib/fileReference";
import type { AttachmentFileLike } from "../model/media";
import { articleExcerpt, readingMinutes } from "../model/article";
import { buildEchoBlocks, resolveMediaPlan } from "../model/media";
import { parseEchoExtension } from "../model/extension";
import type { EchoView, EchoVisibility } from "../model/types";
import { countWords } from "../model/word-count";

function normalizeVisibility(value: string | undefined): EchoVisibility {
  if (value === "public" || value === "protected" || value === "private") return value;
  return "public";
}

function joinOrigin(origin: string, path: string): string {
  if (!origin) return path;
  if (/^https?:\/\//i.test(path)) return path;
  return `${origin.replace(/\/+$/, "")}/${path.replace(/^\/+/, "")}`;
}

function fileHref(file: AttachmentFileLike, origin: string | undefined): string {
  if (file.externalUrl) return file.externalUrl;

  const path = api.files.contentURL(file.id ?? "", file.version);
  return origin ? joinOrigin(origin, path) : path;
}

export interface PresentEchoOptions {
  /**
   * The base a peer's attachment ids resolve against. Local Echoes omit it and
   * keep same-origin `/files/...` paths.
   */
  origin?: string;
}

/**
 * Wire Echo -> presentation Echo. This is the only place that knows how to
 * build attachment URLs, fold optionals, and order the body.
 */
export function presentEcho(echo: Echo, options: PresentEchoOptions = {}): EchoView {
  const visibility = normalizeVisibility(echo.visibility);
  const kind = echo.kind === "article" ? "article" : "echo";
  const rawContent = echo.content ?? "";
  const content = resolveFileReferences(rawContent, (id) =>
    joinOrigin(options.origin ?? "", api.files.contentURL(id)),
  );
  const attachments = echo.attachments ?? [];

  // A cover and inline images already have a place on an Article: the hero and
  // the Markdown body. An unreferenced image is a stale inline reference and
  // must not resurface below the body after its Markdown was deleted.
  const inlineIds = kind === "article" ? referencedFileIds(rawContent) : null;
  const planAttachments = inlineIds
    ? attachments.filter((attachment) => {
        if (attachment.isCover) return false;
        const file = attachment.file;
        if (file?.id && inlineIds.has(file.id)) return false;
        return !(Boolean(file?.meta?.image) || (file?.mimeType ?? "").startsWith("image/"));
      })
    : attachments;

  // The stored arrangement no longer picks a presentation; only `none`, which
  // hid the media, survives as a decision the author made.
  const attachmentPlan = resolveMediaPlan(
    planAttachments,
    (file) => fileHref(file, options.origin),
    echo.layout === "none",
  );

  const cover = attachments.find((attachment) => attachment.isCover)?.file;
  const coverUrl = cover ? fileHref(cover, options.origin) : "";
  const username = echo.authorUsername ?? "";
  const nickname = echo.authorNickname?.trim() ?? "";
  const avatarUrl = echo.authorAvatarFileId
    ? joinOrigin(options.origin ?? "", api.files.contentURL(echo.authorAvatarFileId))
    : "";

  return {
    id: echo.id ?? "",
    author: {
      id: echo.authorId ?? "",
      username,
      displayName: nickname || username || "Ech0",
      avatarUrl,
    },
    kind,
    title: echo.title ?? "",
    status: echo.status === "draft" ? "draft" : "published",
    publishedTime: echo.publishedTime ?? echo.createTime ?? "",
    updateTime: echo.updateTime ?? echo.createTime ?? "",
    coverUrl,
    content,
    createTime: echo.createTime ?? "",
    visibility,
    isPrivate: visibility === "private",
    tags: (echo.tags ?? [])
      .map((tag) => ({ id: tag.id ?? "", label: tag.label ?? "" }))
      .filter((tag) => tag.id !== "" && tag.label !== ""),
    reactions: (echo.reactions ?? []).map((reaction) => ({
      key: reaction.reaction ?? "",
      emoji: reaction.emoji ?? "",
      count: reaction.count ?? 0,
      reacted: reaction.reacted ?? false,
    })),
    likes: {
      count: echo.likeCount ?? 0,
      liked: echo.liked ?? false,
    },
    commentCount: echo.commentCount ?? 0,
    blocks: buildEchoBlocks(content, attachmentPlan),
    extension: parseEchoExtension(echo.extension),
    wordCount: countWords(content),
    excerpt: kind === "article" ? articleExcerpt(content) : "",
    readingMinutes: readingMinutes(content),
  };
}
