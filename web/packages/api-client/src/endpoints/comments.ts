import type { Complete, RequestBody, SuccessBody } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import { ApiError } from "../http/errors";
import type { Comment, CommentForm, CommentStatus } from "../types";
import { durationMs } from "../http/time";
import type { PageResult } from "./echoes";

const ECHO_COMMENTS = "/api/v1/echoes/{echoId}/comments" as const;
const QUERY = "/api/v1/comments:query" as const;
const ISSUE_FORM = "/api/v1/comments:issueCommentForm" as const;
const SUBMIT = "/api/v1/comments:submitComment" as const;
const COMMENT = "/api/v1/comments/{id}" as const;
const MODERATE = "/api/v1/comments:moderate" as const;

export interface CommentInput {
  echoId: string;
  parentId?: string;
  authorName?: string;
  authorEmail?: string;
  authorWebsite?: string;
  content?: string;
  formToken?: string;
  honeypot?: string;
  captchaToken?: string;
}

export interface AdminCommentQuery {
  pageSize?: number;
  pageToken?: string;
  status?: CommentStatus;
  echoId?: string;
  search?: string;
  pinned?: boolean;
}

export async function listEchoComments(
  ctx: ApiContext,
  echoId: string,
  page: { pageSize?: number; pageToken?: string } = {},
): Promise<PageResult<Comment>> {
  const response = await ctx.request<Complete<SuccessBody<typeof ECHO_COMMENTS, "get">>>({
    method: "get",
    path: ECHO_COMMENTS.replace("{echoId}", encodeURIComponent(echoId)),
    query: { pageSize: page.pageSize, pageToken: page.pageToken },
  });
  return { items: response.comments, nextPageToken: response.nextPageToken };
}

export async function listComments(
  ctx: ApiContext,
  query: { pageSize?: number; pageToken?: string } = {},
): Promise<PageResult<Comment>> {
  const response = await ctx.request<Complete<SuccessBody<typeof QUERY, "post">>>({
    method: "post",
    path: QUERY,
    body: query,
  });
  return { items: response.comments, nextPageToken: response.nextPageToken };
}

export async function listAdminComments(
  ctx: ApiContext,
  query: AdminCommentQuery = {},
): Promise<PageResult<Comment>> {
  const body = {
    pageSize: query.pageSize,
    pageToken: query.pageToken,
    status: query.status,
    echoId: query.echoId,
    search: query.search,
    pinned: query.pinned,
    moderation: true,
  } satisfies RequestBody<typeof QUERY, "post">;
  const response = await ctx.request<Complete<SuccessBody<typeof QUERY, "post">>>({
    method: "post",
    path: QUERY,
    body,
  });
  return { items: response.comments, nextPageToken: response.nextPageToken };
}

export async function getCommentForm(ctx: ApiContext, echoId: string): Promise<CommentForm> {
  const body = { echoId } satisfies RequestBody<typeof ISSUE_FORM, "post">;
  const response = await ctx.request<Complete<SuccessBody<typeof ISSUE_FORM, "post">>>({
    method: "post",
    path: ISSUE_FORM,
    body,
  });
  if (!response.form)
    throw new ApiError("The comment form is missing from the response", { kind: "decode" });
  const form = response.form;
  return {
    ...form,
    echoId: form.echoId ?? "",
    enabled: form.enabled ?? false,
    requireApproval: form.requireApproval ?? false,
    captchaEnabled: form.captchaEnabled ?? false,
    formToken: form.formToken ?? "",
    minSubmitDelay: form.minSubmitDelay ?? "",
    maxAge: form.maxAge ?? "",
    minSubmitMs: durationMs(form.minSubmitDelay),
    maxAgeSeconds: Math.round(durationMs(form.maxAge) / 1000),
  };
}

export function createComment(ctx: ApiContext, input: CommentInput): Promise<Comment> {
  const body = {
    comment: {
      echoId: input.echoId,
      parentId: input.parentId,
      authorName: input.authorName,
      authorWebsite: input.authorWebsite,
      content: input.content,
    },
    authorEmail: input.authorEmail,
    formToken: input.formToken ?? "",
    honeypot: input.honeypot,
    captchaToken: input.captchaToken,
  } satisfies RequestBody<typeof SUBMIT, "post">;
  return ctx
    .request<Complete<SuccessBody<typeof SUBMIT, "post">>>({ method: "post", path: SUBMIT, body })
    .then((response) => {
      if (!response.comment) {
        throw new ApiError("The comment is missing from the response", { kind: "decode" });
      }
      return response.comment;
    });
}

export function updateCommentStatus(
  ctx: ApiContext,
  id: string,
  status: CommentStatus,
  version?: string,
): Promise<Comment> {
  return ctx.request<Complete<SuccessBody<typeof COMMENT, "patch">>>({
    method: "patch",
    path: COMMENT.replace("{id}", encodeURIComponent(id)),
    query: { updateMask: "status", status },
    body: { version },
  });
}

export function updateCommentPinned(
  ctx: ApiContext,
  id: string,
  pinned: boolean,
  version?: string,
): Promise<Comment> {
  return ctx.request<Complete<SuccessBody<typeof COMMENT, "patch">>>({
    method: "patch",
    path: COMMENT.replace("{id}", encodeURIComponent(id)),
    query: { updateMask: "pinned" },
    body: { pinned, version },
  });
}

export function deleteComment(ctx: ApiContext, id: string): Promise<void> {
  return ctx.request<void>({
    method: "delete",
    path: COMMENT.replace("{id}", encodeURIComponent(id)),
  });
}

export function batchUpdateComments(
  ctx: ApiContext,
  action: "approve" | "reject" | "delete",
  ids: string[],
): Promise<void> {
  const body = { action, ids } satisfies RequestBody<typeof MODERATE, "post">;
  return ctx.request<void>({ method: "post", path: MODERATE, body });
}
