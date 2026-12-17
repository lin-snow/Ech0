import type { Present, RequestBody, ResponseBody, Schema } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import { ApiError } from "../http/errors";
import { trimTrailingSlashes } from "../http/url";
import type {
  Ech0File,
  FileMeta,
  FileMetaPayload,
  LivePhotoFamily,
  LivePhotoMotion,
  LivePhotoVerdict,
  MotionRole,
} from "../types";
import type { PageResult } from "./echoes";

const QUERY = "/api/v1/files:query" as const;
const FILE = "/api/v1/files/{id}" as const;
const LINK = "/api/v1/files" as const;
const LIVE_PHOTO = "/files/livephoto" as const;
const UPLOADS = "/files/uploads" as const;
const UPLOAD = "/files/uploads/{id}" as const;
const UPLOAD_STATUS = "/files/uploads/{id}/status" as const;
const UPLOAD_COMPLETE = "/files/uploads/{id}/complete" as const;
const UPLOAD_ABORT = "/files/uploads/{id}" as const;
const UPLOAD_FILES = "/files/upload" as const;

function sessionView(response: Schema<"UploadSession">): UploadSession {
  return {
    uploadId: response.uploadId,
    offset: Number(response.offset ?? 0),
    size: Number(response.sizeBytes ?? 0),
    chunkSize: Number(response.chunkSizeBytes ?? 0),
    expiresAt: response.expiresAt ?? "",
    fileId: response.fileId,
  };
}

export interface UploadSession {
  uploadId: string;
  offset: number;
  size: number;
  chunkSize: number;
  expiresAt: string;
  fileId?: string;
}

export interface FileUploadOptions {
  storageId?: string;
  onProgress?: (percent: number) => void;
  signal?: AbortSignal;
  metas?: (FileMetaPayload | undefined)[];
}

export async function listFiles(
  ctx: ApiContext,
  query: {
    pageSize?: number;
    pageToken?: string;
    search?: string;
    status?: string;
  } = {},
): Promise<PageResult<Ech0File>> {
  const body = query satisfies RequestBody<typeof QUERY, "post">;
  const response = await ctx.request<ResponseBody<typeof QUERY, "post">>({
    method: "post",
    path: QUERY,
    body,
  });
  return {
    items: (response.files ?? []).map(fileView),
    nextPageToken: response.nextPageToken ?? "",
  };
}

export function getFile(ctx: ApiContext, id: string): Promise<Ech0File> {
  return ctx
    .request<ResponseBody<typeof FILE, "get">>({
      method: "get",
      path: FILE.replace("{id}", encodeURIComponent(id)),
    })
    .then(fileView);
}

export function renameFile(ctx: ApiContext, id: string, name: string): Promise<Ech0File> {
  return ctx
    .request<ResponseBody<typeof FILE, "patch">>({
      method: "patch",
      path: FILE.replace("{id}", encodeURIComponent(id)),
      query: { updateMask: "label" },
      body: { label: name },
    })
    .then(fileView);
}

export function setFileAlt(ctx: ApiContext, id: string, alt: string): Promise<Ech0File> {
  return ctx
    .request<ResponseBody<typeof FILE, "patch">>({
      method: "patch",
      path: FILE.replace("{id}", encodeURIComponent(id)),
      query: { updateMask: "alt" },
      body: { alt },
    })
    .then(fileView);
}

export function setFileMeta(ctx: ApiContext, id: string, meta: FileMetaPayload): Promise<Ech0File> {
  return ctx
    .request<ResponseBody<typeof FILE, "patch">>({
      method: "patch",
      path: FILE.replace("{id}", encodeURIComponent(id)),
      query: { updateMask: "meta" },
      body: { meta: toUploadMeta(meta) },
    })
    .then(fileView);
}

export function deleteFile(ctx: ApiContext, id: string): Promise<void> {
  return ctx.request<void>({
    method: "delete",
    path: FILE.replace("{id}", encodeURIComponent(id)),
  });
}

export function createFileLink(
  ctx: ApiContext,
  input: { name?: string; url: string; contentType?: string; alt?: string },
): Promise<Ech0File> {
  const body = {
    externalUrl: input.url,
    label: input.name ?? "",
    alt: input.alt ?? "",
    mimeType: input.contentType ?? "",
  } satisfies RequestBody<typeof LINK, "post">;
  return ctx
    .request<ResponseBody<typeof LINK, "post">>({ method: "post", path: LINK, body })
    .then(fileView);
}

export function analyzeLivePhoto(
  ctx: ApiContext,
  family: LivePhotoFamily,
  fileIds: string[],
): Promise<LivePhotoVerdict> {
  const body = {
    family,
    files: fileIds,
  } satisfies RequestBody<typeof LIVE_PHOTO, "post">;
  return ctx
    .request<ResponseBody<typeof LIVE_PHOTO, "post">>({ method: "post", path: LIVE_PHOTO, body })
    .then((response) => ({
      detected: response.detected,
      family: response.family as LivePhotoFamily,
      reason: response.reason as LivePhotoVerdict["reason"],
      groupId: response.groupId,
      files: response.files?.map((file) => ({
        fileId: file.fileId ?? "",
        role: file.role as MotionRole,
        motion: file.motion as LivePhotoMotion,
      })),
    }));
}

export interface BeginUploadInput {
  name: string;
  size: number;
  contentType: string;
  storageId: string;
  meta?: FileMetaPayload;
}

export async function beginUpload(
  ctx: ApiContext,
  input: BeginUploadInput,
): Promise<UploadSession> {
  const body = {
    storageId: input.storageId ?? "",
    label: input.name,
    sizeBytes: input.size,
    mimeType: input.contentType,
    meta: toUploadMeta(input.meta),
  } satisfies RequestBody<typeof UPLOADS, "post">;
  const response = await ctx.request<ResponseBody<typeof UPLOADS, "post">>({
    method: "post",
    path: UPLOADS,
    body,
  });
  return sessionView(response);
}

export async function getUploadStatus(ctx: ApiContext, uploadId: string): Promise<UploadSession> {
  const response = await ctx.request<ResponseBody<typeof UPLOAD_STATUS, "get">>({
    method: "get",
    path: UPLOAD_STATUS.replace("{id}", encodeURIComponent(uploadId)),
  });
  return sessionView(response);
}

export function appendUploadChunk(
  ctx: ApiContext,
  uploadId: string,
  offset: number,
  chunk: Blob,
  signal?: AbortSignal,
): Promise<UploadSession> {
  return ctx
    .request<ResponseBody<typeof UPLOAD, "patch">>({
      method: "patch",
      path: UPLOAD.replace("{id}", encodeURIComponent(uploadId)),
      headers: {
        "Content-Type": "application/octet-stream",
        "Upload-Offset": String(offset),
      },
      bodyInit: chunk,
      signal,
    })
    .then(sessionView);
}

export function completeUpload(ctx: ApiContext, uploadId: string): Promise<Ech0File> {
  return ctx
    .request<ResponseBody<typeof UPLOAD_COMPLETE, "post">>({
      method: "post",
      path: UPLOAD_COMPLETE.replace("{id}", encodeURIComponent(uploadId)),
    })
    .then(fileView);
}

export function abortUpload(ctx: ApiContext, uploadId: string): Promise<void> {
  return ctx.request<void>({
    method: "delete",
    path: UPLOAD_ABORT.replace("{id}", encodeURIComponent(uploadId)),
  });
}

export function uploadFiles(
  ctx: ApiContext,
  files: File[],
  options: FileUploadOptions = {},
): Promise<Ech0File[]> {
  if (!ctx.upload) {
    return Promise.reject(
      new ApiError("This transport does not support uploads", { kind: "unsupported" }),
    );
  }
  const form = new FormData();
  for (const file of files) form.append("file", file, file.name);
  if (options.storageId) form.append("storage", options.storageId);
  form.append(
    "meta",
    JSON.stringify(files.map((_, index) => toUploadMeta(options.metas?.[index]) ?? null)),
  );
  return ctx
    .upload<ResponseBody<typeof UPLOAD_FILES, "post">>({
      path: UPLOAD_FILES,
      form,
      signal: options.signal,
      onProgress: options.onProgress,
    })
    .then((response) => (response.files ?? []).map(fileView));
}

/** The gateway's File message: camelCase, byte size as int64. */
function fileView(raw: Schema<"File">): Ech0File {
  const file = raw as Present<Schema<"File">>;
  const externalUrl = file.externalUrl ?? "";
  return {
    id: file.id ?? "",
    kind: externalUrl ? "linked" : "managed",
    name: file.label ?? "",
    alt: file.alt ?? "",
    size: Number(file.sizeBytes ?? 0),
    contentType: file.mimeType ?? "",
    url: externalUrl,
    etag: "",
    createTime: file.createTime ?? "",
    meta: file.meta as FileMeta | undefined,
  };
}

function toUploadMeta(meta: FileMetaPayload | undefined): Record<string, unknown> | undefined {
  return meta ? { kind: meta.kind, payload: meta.payload } : undefined;
}

/** The gateway serves file bytes at a stable path; version busts cached images. */
export function fileContentURL(baseURL: string, id: string, version?: string): string {
  const prefix = trimTrailingSlashes(baseURL);
  const query = version ? `?v=${encodeURIComponent(version)}` : "";
  return `${prefix}/files/${id}/content${query}`;
}
