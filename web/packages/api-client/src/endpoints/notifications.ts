import type { RequestBody, ResponseBody, Schema } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import { ApiError } from "../http/errors";
import type {
  CommentCreatedNotification,
  CommentModeratedNotification,
  EchoLikedNotification,
  Notification,
  NotificationCategory,
  NotificationChannel,
  NotificationPreference,
} from "../types";

const QUERY = "/api/v1/notifications:query" as const;
const COUNT = "/api/v1/notifications:count" as const;
const ACKNOWLEDGE = "/api/v1/notifications/{notification}:acknowledge" as const;
const ACKNOWLEDGE_ALL = "/api/v1/notifications:acknowledge" as const;
const TEST = "/api/v1/notifications:testNotification" as const;
const PREFERENCES_QUERY = "/api/v1/notificationPreferences:query" as const;
const PREFERENCES_CONFIGURE =
  "/api/v1/notificationPreferences:configureNotificationPreference" as const;

export interface NotificationQuery {
  pageSize?: number;
  pageToken?: string;
  unreadOnly?: boolean;
}

export interface NotificationPage {
  items: Notification[];
  nextPageToken: string;
}

export async function queryNotifications(
  ctx: ApiContext,
  query: NotificationQuery = {},
): Promise<NotificationPage> {
  const body = {
    pageSize: query.pageSize,
    pageToken: query.pageToken,
    unreadOnly: query.unreadOnly,
  } satisfies RequestBody<typeof QUERY, "post">;
  const response = await ctx.request<ResponseBody<typeof QUERY, "post">>({
    method: "post",
    path: QUERY,
    body,
  });
  return {
    items: (response.notifications ?? []).map(notificationView),
    nextPageToken: response.nextPageToken ?? "",
  };
}

export async function countUnreadNotifications(ctx: ApiContext): Promise<number> {
  const response = await ctx.request<ResponseBody<typeof COUNT, "get">>({
    method: "get",
    path: COUNT,
  });
  return response.count ?? 0;
}

export async function acknowledgeNotification(ctx: ApiContext, id: string): Promise<Notification> {
  const name = `notifications/${id}`;
  const body = { name } satisfies RequestBody<typeof ACKNOWLEDGE, "post">;
  const response = await ctx.request<ResponseBody<typeof ACKNOWLEDGE, "post">>({
    method: "post",
    path: ACKNOWLEDGE.replace("{notification}", encodeURIComponent(id)),
    body,
  });
  if (!response.notification) {
    throw new ApiError("The notification is missing from the response", { kind: "decode" });
  }
  return notificationView(response.notification);
}

export async function acknowledgeAllNotifications(ctx: ApiContext): Promise<number> {
  const body = {} satisfies RequestBody<typeof ACKNOWLEDGE_ALL, "post">;
  const response = await ctx.request<ResponseBody<typeof ACKNOWLEDGE_ALL, "post">>({
    method: "post",
    path: ACKNOWLEDGE_ALL,
    body,
  });
  return response.updated ?? 0;
}

export async function sendTestNotification(ctx: ApiContext): Promise<void> {
  const body = {} satisfies RequestBody<typeof TEST, "post">;
  await ctx.request<ResponseBody<typeof TEST, "post">>({ method: "post", path: TEST, body });
}

export async function queryNotificationPreferences(
  ctx: ApiContext,
): Promise<NotificationPreference[]> {
  const body = {} satisfies RequestBody<typeof PREFERENCES_QUERY, "post">;
  const response = await ctx.request<ResponseBody<typeof PREFERENCES_QUERY, "post">>({
    method: "post",
    path: PREFERENCES_QUERY,
    body,
  });
  return (response.preferences ?? []).map(notificationPreferenceView);
}

export interface ConfigureNotificationPreferenceInput {
  category: NotificationCategory;
  channel: NotificationChannel;
  /** Omit to clear the override and follow the site policy. */
  enabled?: boolean;
}

export async function configureNotificationPreference(
  ctx: ApiContext,
  input: ConfigureNotificationPreferenceInput,
): Promise<NotificationPreference> {
  const body = {
    category: input.category,
    channel: input.channel,
    enabled: input.enabled,
  } satisfies RequestBody<typeof PREFERENCES_CONFIGURE, "post">;
  const response = await ctx.request<ResponseBody<typeof PREFERENCES_CONFIGURE, "post">>({
    method: "post",
    path: PREFERENCES_CONFIGURE,
    body,
  });
  if (!response.preference) {
    throw new ApiError("The preference is missing from the response", { kind: "decode" });
  }
  return notificationPreferenceView(response.preference);
}

function notificationView(raw: Schema<"Notification">): Notification {
  const notification: Notification = {
    id: raw.id ?? "",
    kind: raw.kind ?? "",
    category: (raw.category ?? "system") as NotificationCategory,
    actorId: raw.actorId || undefined,
    subjectType: raw.subjectType ?? "",
    subjectId: raw.subjectId ?? "",
    createTime: raw.createTime ?? "",
    readTime: raw.readTime,
  };
  if (raw.commentCreated) {
    notification.commentCreated = {
      commentId: raw.commentCreated.commentId ?? "",
      echoId: raw.commentCreated.echoId ?? "",
      author: raw.commentCreated.author ?? "",
      content: raw.commentCreated.content ?? "",
    } satisfies CommentCreatedNotification;
  }
  if (raw.commentModerated) {
    notification.commentModerated = {
      commentId: raw.commentModerated.commentId ?? "",
      echoId: raw.commentModerated.echoId ?? "",
      status: raw.commentModerated.status ?? "",
    } satisfies CommentModeratedNotification;
  }
  if (raw.echoLiked) {
    notification.echoLiked = {
      echoId: raw.echoLiked.echoId ?? "",
      actor: raw.echoLiked.actor ?? "",
      excerpt: raw.echoLiked.excerpt ?? "",
    } satisfies EchoLikedNotification;
  }
  return notification;
}

function notificationPreferenceView(raw: Schema<"NotificationPreference">): NotificationPreference {
  return {
    category: (raw.category ?? "system") as NotificationCategory,
    channel: (raw.channel ?? "email") as NotificationChannel,
    enabled: raw.enabled ?? false,
    overridden: raw.overridden ?? false,
    siteEnabled: raw.siteEnabled ?? false,
  };
}
