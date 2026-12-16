import type { Echo, EchoDraft, Visibility } from "@ech0/api-client";
import { api } from "@/api/client";
import { referencedFileIds, resolveFileReferences } from "@/lib/fileReference";
import type { TagRef } from "@/shared/ui/TagLink";
import { insertImages, type EditorSelection, type TextEdit } from "@/lib/markdown";

export type ArticleStatus = "draft" | "published";

export interface ArticleAttachment {
  fileId: string;
  position: number;
  isCover: boolean;
  isImage: boolean;
  url: string;
  name: string;
}

export interface ArticleState {
  title: string;
  content: string;
  visibility: Visibility;
  tags: TagRef[];
  attachments: ArticleAttachment[];
}

export interface UploadedArticleImage {
  id: string;
  url?: string;
  version?: string;
  name?: string;
}

export function normalizeVisibility(value: string | undefined): Visibility {
  if (value === "public" || value === "protected" || value === "private") return value;
  return "public";
}

export function attachmentUrl(fileId: string, version: string | undefined, externalUrl: string | undefined) {
  return externalUrl || api.files.contentURL(fileId, version);
}

export function articleStateFromEcho(echo: Echo): ArticleState {
  const attachments: ArticleAttachment[] = (echo.attachments ?? []).flatMap((attachment, index) => {
    const file = attachment.file;
    const fileId = file?.id;
    if (!fileId) return [];
    return [
      {
        fileId,
        position: attachment.position ?? index,
        isCover: Boolean(attachment.isCover),
        isImage:
          Boolean(file.meta?.image) || (file.mimeType ?? "").startsWith("image/"),
        url: attachmentUrl(fileId, file.version, file.externalUrl),
        name: file.label ?? "",
      },
    ];
  });

  attachments.sort((left, right) => left.position - right.position);

  return {
    title: echo.title ?? "",
    content: echo.content ?? "",
    visibility: normalizeVisibility(echo.visibility),
    tags: (echo.tags ?? []).flatMap((tag) => {
      const id = tag.id;
      if (!id) return [];
      return [{ id, label: tag.label ?? "" }];
    }),
    attachments,
  };
}

export function articleDraftFromState(state: ArticleState): EchoDraft {
  const referenced = referencedFileIds(state.content);
  const attachments = state.attachments.filter(
    (attachment) =>
      attachment.isCover ||
      !attachment.isImage ||
      referenced.has(attachment.fileId),
  );
  return {
    kind: "article",
    title: state.title,
    content: state.content,
    visibility: state.visibility,
    tagIds: state.tags.map((tag) => tag.id),
    attachments: attachments.map((attachment, index) => ({
      fileId: attachment.fileId,
      position: index,
      isCover: attachment.isCover,
    })),
    layout: "none",
  };
}

/**
 * Insert uploaded files into the Markdown body and attach them to the draft in
 * one state transition. A single image takes selected text as its alt; batches
 * use each file's own name and stand as separate paragraphs.
 */
export function insertArticleImages(
  state: ArticleState,
  selection: EditorSelection,
  uploaded: readonly UploadedArticleImage[],
  fallbackAlt: string,
): { state: ArticleState; selection: EditorSelection } {
  if (uploaded.length === 0) return { state, selection };
  const selectedAlt = state.content
    .slice(selection.start, selection.end)
    .replace(/\s+/g, " ")
    .trim();
  const edit: TextEdit = insertImages(
    state.content,
    selection,
    uploaded.map((image) => ({
      fileId: image.id,
      alt:
        (uploaded.length === 1 ? selectedAlt : "") ||
        image.name?.trim() ||
        fallbackAlt,
    })),
  );
  const known = new Set(state.attachments.map((attachment) => attachment.fileId));
  const attachments = [...state.attachments];
  for (const image of uploaded) {
    if (known.has(image.id)) continue;
    known.add(image.id);
    attachments.push({
      fileId: image.id,
      position: attachments.length,
      isCover: false,
      isImage: true,
      url: attachmentUrl(image.id, image.version, image.url),
      name: image.name ?? "",
    });
  }
  return {
    state: { ...state, content: edit.content, attachments },
    selection: edit.selection,
  };
}

/**
 * Preview and editor surfaces read the authored body before presentation
 * resolves its file references, so resolve them here the same way.
 */
export function resolveArticleContent(content: string): string {
  return resolveFileReferences(content, (id) => api.files.contentURL(id));
}
