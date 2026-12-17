import type { Complete, Present, ResponseBody, Schema, SuccessBody } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import { ApiError } from "../http/errors";
import type {
  Attachment,
  Echo,
  EchoDraft,
  EchoExtensionDraft,
  EchoLike,
  EchoLikePage,
  EchoQuery,
  EchoRequest,
  EchoSortKey,
  ReactionCount,
  ReactionEmoji,
  ReactionKey,
  Tag,
  TagRef,
} from "../types";
import { toRFC3339 } from "../http/time";

const QUERY = "/api/v1/echoes" as const;
const CREATE = "/api/v1/echoes" as const;
const ECHO = "/api/v1/echoes/{id}" as const;
// The server treats the aggregate as a replacement. Name every editable field
// so an omitted body field still clears its stored value, and never let the
// gateway derive a mask that includes readonly paths such as create_time.
const ECHO_UPDATE_MASK =
  "title,content,layout,visibility,attachments,tags,extension" as const;
const ATTACH = "/api/v1/echoes/{id}:attachFile" as const;
const DETACH = "/api/v1/echoes/{id}:detachFile" as const;
const RANDOM = "/api/v1/echoes:sampleEcho" as const;
const REACTION = "/api/v1/echoes/{id}:{action}" as const;
const LIKE = "/api/v1/echoes/{id}:like" as const;
const UNLIKE = "/api/v1/echoes/{id}:unlike" as const;
const LIKES = "/api/v1/echoes/{id}/likes" as const;
const PUBLISH = "/api/v1/echoes/{id}:publish" as const;
const UNPUBLISH = "/api/v1/echoes/{id}:unpublish" as const;
const COVER = "/api/v1/echoes/{id}:setCover" as const;
const REACTION_CATALOG = "/api/v1/reactions" as const;
const TAGS = "/api/v1/tags" as const;
const TAG = "/api/v1/tags/{id}" as const;

export interface PageResult<T> {
  items: T[];
  nextPageToken: string;
}

export type EchoPage = PageResult<Echo>;

function echoOrder(sortBy: EchoSortKey, sortOrder: "asc" | "desc" | undefined): string {
  if (sortOrder === "asc") return `${sortBy} asc`;
  if (sortOrder === "desc") return `${sortBy} desc`;
  return sortBy;
}

export async function listEchos(ctx: ApiContext, query: EchoQuery = {}): Promise<EchoPage> {
  const response = await ctx.request<ResponseBody<typeof QUERY, "get">>({
    method: "get",
    path: QUERY,
    query: {
      pageSize: query.pageSize,
      pageToken: query.pageToken,
      search: query.search,
      tagIds: query.tagIds,
      order: echoOrder(
        query.sortBy ?? (query.status === "draft" ? "updated_at" : "published_at"),
        query.sortOrder,
      ),
      startTime: toRFC3339(query.dateFrom),
      endTime: toRFC3339(query.dateTo),
      visibility:
        query.visibility === "all" || query.visibility === undefined ? "" : query.visibility,
      mine: query.mine,
      authorUsername: query.authorUsername,
      kind: query.kind,
      status: query.status,
    },
  });
  return {
    items: (response.echoes ?? []).map(echoView),
    nextPageToken: response.nextPageToken ?? "",
  };
}

export async function createEcho(ctx: ApiContext, draft: EchoDraft): Promise<Echo> {
  const response = await ctx.request<ResponseBody<typeof CREATE, "post">>({
    method: "post",
    path: CREATE,
    body: toEchoRequest(draft),
  });
  return echoView(response);
}

export async function getEcho(ctx: ApiContext, id: string): Promise<Echo> {
  return echoView(
    await ctx.request<ResponseBody<typeof ECHO, "get">>({
      method: "get",
      path: ECHO.replace("{id}", encodeURIComponent(id)),
    }),
  );
}

export async function updateEcho(
  ctx: ApiContext,
  id: string,
  draft: EchoDraft,
  version: string,
): Promise<Echo> {
  return echoView(
    await ctx.request<ResponseBody<typeof ECHO, "patch">>({
      method: "patch",
      path: ECHO.replace("{id}", encodeURIComponent(id)),
      query: { updateMask: ECHO_UPDATE_MASK },
      body: toEchoUpdate(draft, version),
    }),
  );
}

export function publishEcho(ctx: ApiContext, id: string): Promise<Echo> {
  return ctx
    .request<ResponseBody<typeof PUBLISH, "post">>({
      method: "post",
      path: PUBLISH.replace("{id}", encodeURIComponent(id)),
      body: {},
    })
    .then(echoView);
}

export function unpublishEcho(ctx: ApiContext, id: string): Promise<Echo> {
  return ctx
    .request<ResponseBody<typeof UNPUBLISH, "post">>({
      method: "post",
      path: UNPUBLISH.replace("{id}", encodeURIComponent(id)),
      body: {},
    })
    .then(echoView);
}

export function setEchoCover(ctx: ApiContext, id: string, fileId: string): Promise<Echo> {
  return ctx
    .request<ResponseBody<typeof COVER, "post">>({
      method: "post",
      path: COVER.replace("{id}", encodeURIComponent(id)),
      body: { fileId },
    })
    .then(echoView);
}

export function deleteEcho(ctx: ApiContext, id: string): Promise<void> {
  return ctx.request<void>({
    method: "delete",
    path: ECHO.replace("{id}", encodeURIComponent(id)),
  });
}

export function attachEchoFile(
  ctx: ApiContext,
  id: string,
  input: { fileId: string; position: number; expectedVersion?: string },
): Promise<Echo> {
  return ctx
    .request<ResponseBody<typeof ATTACH, "post">>({
      method: "post",
      path: ATTACH.replace("{id}", encodeURIComponent(id)),
      body: input,
    })
    .then(echoView);
}

export function detachEchoFile(
  ctx: ApiContext,
  id: string,
  input: { fileId: string; expectedVersion?: string },
): Promise<Echo> {
  return ctx
    .request<ResponseBody<typeof DETACH, "post">>({
      method: "post",
      path: DETACH.replace("{id}", encodeURIComponent(id)),
      body: input,
    })
    .then(echoView);
}

export async function randomEcho(ctx: ApiContext): Promise<Echo> {
  const response = await ctx.request<ResponseBody<typeof RANDOM, "get">>({
    method: "get",
    path: RANDOM,
  });
  if (!response.echo)
    throw new ApiError("The echo is missing from the response", { kind: "decode" });
  return echoView(response.echo);
}

export function addReaction(
  ctx: ApiContext,
  id: string,
  reaction: ReactionKey,
): Promise<ReactionCount[]> {
  return react(ctx, id, "addReaction", reaction);
}

export function removeReaction(
  ctx: ApiContext,
  id: string,
  reaction: ReactionKey,
): Promise<ReactionCount[]> {
  return react(ctx, id, "removeReaction", reaction);
}

async function react(
  ctx: ApiContext,
  id: string,
  action: "addReaction" | "removeReaction",
  reaction: ReactionKey,
): Promise<ReactionCount[]> {
  const response = await ctx.request<Schema<"Echo">>({
    method: "post",
    path: REACTION.replace("{id}", encodeURIComponent(id)).replace("{action}", action),
    body: { reaction },
  });
  // Gateway reads emit every default; the contract keeps them optional.
  return (response.reactions ?? []) as ReactionCount[];
}

export function listReactionCatalog(ctx: ApiContext): Promise<ReactionEmoji[]> {
  return ctx
    .request<ResponseBody<typeof REACTION_CATALOG, "get">>({
      method: "get",
      path: REACTION_CATALOG,
    })
    .then((response) => (response.reactions ?? []) as ReactionEmoji[]);
}

export function likeEcho(ctx: ApiContext, id: string): Promise<Echo> {
  return ctx
    .request<ResponseBody<typeof LIKE, "post">>({
      method: "post",
      path: LIKE.replace("{id}", encodeURIComponent(id)),
    })
    .then(echoView);
}

export function unlikeEcho(ctx: ApiContext, id: string): Promise<Echo> {
  return ctx
    .request<ResponseBody<typeof UNLIKE, "post">>({
      method: "post",
      path: UNLIKE.replace("{id}", encodeURIComponent(id)),
    })
    .then(echoView);
}

export async function listEchoLikes(
  ctx: ApiContext,
  id: string,
  query: { pageSize?: number; pageToken?: string } = {},
): Promise<EchoLikePage> {
  const response = await ctx.request<ResponseBody<typeof LIKES, "get">>({
    method: "get",
    path: LIKES.replace("{id}", encodeURIComponent(id)),
    query: { pageSize: query.pageSize, pageToken: query.pageToken },
  });
  const actors: EchoLike[] = [];
  for (const actor of response.actors ?? []) {
    if (!actor.user) continue;
    const { id = "", username = "", nickname = "", avatarFileId = "" } = actor.user;
    actors.push({
      user: { id, username, nickname, avatarFileId },
      likedTime: actor.likedTime ?? "",
    });
  }
  return {
    actors,
    visitorCount: response.visitorCount ?? 0,
    nextPageToken: response.nextPageToken ?? "",
  };
}

export interface TagPage {
  items: Tag[];
}

export function listTags(ctx: ApiContext): Promise<TagPage> {
  return ctx
    .request<Complete<SuccessBody<typeof TAGS, "get">>>({ method: "get", path: TAGS })
    .then((response) => ({ items: response.tags }));
}

export function createTag(ctx: ApiContext, label: string): Promise<Tag> {
  return ctx.request<Complete<SuccessBody<typeof TAGS, "post">>>({
    method: "post",
    path: TAGS,
    body: { label },
  });
}

export function deleteTag(ctx: ApiContext, id: string): Promise<void> {
  return ctx.request<void>({
    method: "delete",
    path: TAG.replace("{id}", encodeURIComponent(id)),
  });
}

type EchoWire = { -readonly [K in keyof Schema<"Echo">]: Schema<"Echo">[K] };

export function echoView(raw: Schema<"Echo">): Echo {
  const echo = raw as Present<Schema<"Echo">>;
  return {
    ...echo,
    attachments: (echo.attachments ?? []).map(
      (attachment) =>
        ({
          ...attachment,
          position: attachment.position ?? 0,
        }) as Attachment,
    ),
    tags: (echo.tags ?? []) as TagRef[],
    // The payload is client-owned JSON; the schema can only type it as an object.
    extension: echo.extension as unknown as EchoExtensionDraft | null | undefined,
  };
}

function toEchoRequest(draft: EchoDraft): EchoRequest {
  const request: EchoWire = {
    kind: draft.kind,
    title: draft.title ?? "",
    content: draft.content,
    attachments: (draft.attachments ?? []).map((attachment) => ({
      file: attachment.fileId ? { id: attachment.fileId } : undefined,
      position: attachment.position ?? 0,
      isCover: attachment.isCover ?? false,
    })),
    layout: draft.layout ?? "",
    visibility: draft.visibility ?? "",
  };
  if (draft.extension) {
    request.extension = {
      type: draft.extension.type,
      schemaVersion: 1,
      payload: draft.extension.payload,
    };
  }
  if (draft.tagIds?.length) {
    request.tags = draft.tagIds.map((id) => ({ id }));
  }
  const createTime = toRFC3339(draft.createTime);
  if (createTime) request.createTime = createTime;
  return request;
}

function toEchoUpdate(draft: EchoDraft, version: string): EchoRequest {
  // Kind and create_time are fixed after creation. They have no writable
  // update paths, so the update body must not carry them.
  const { kind: _kind, createTime: _createTime, ...request } = toEchoRequest(draft);
  return { ...request, version };
}
