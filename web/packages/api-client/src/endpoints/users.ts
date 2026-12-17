import type { Complete, RequestBody, SuccessBody } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import type { Role, User, UserStatus } from "../types";
import type { PageResult } from "./echoes";

const USERS = "/api/v1/users" as const;
const USER = "/api/v1/users/{id}" as const;
const TRANSFER = "/api/v1/users/{id}:transferOwnership" as const;
const PURGE = "/api/v1/users/{id}:purge" as const;
const PROFILE_MASK = "username,nickname,email,avatar_file_id,locale,time_zone";

export interface CurrentUserInput {
  username: string;
  nickname?: string;
  email?: string;
  avatarFileId?: string;
  locale?: string;
  timezone?: string;
  expectedVersion?: string;
}

export async function listUsers(
  ctx: ApiContext,
  page: { pageSize?: number; pageToken?: string } = {},
): Promise<PageResult<User>> {
  const response = await ctx.request<Complete<SuccessBody<typeof USERS, "get">>>({
    method: "get",
    path: USERS,
    query: { pageSize: page.pageSize, pageToken: page.pageToken },
  });
  return { items: response.users, nextPageToken: response.nextPageToken };
}

export function updateCurrentUser(ctx: ApiContext, input: CurrentUserInput): Promise<User> {
  const body = {
    username: input.username,
    nickname: input.nickname ?? "",
    email: input.email ?? "",
    avatarFileId: input.avatarFileId ?? "",
    locale: input.locale ?? "",
    timeZone: input.timezone ?? "",
    version: input.expectedVersion,
  } satisfies RequestBody<typeof USER, "patch">;
  return ctx.request<Complete<SuccessBody<typeof USER, "patch">>>({
    method: "patch",
    path: USER.replace("{id}", "me"),
    query: { updateMask: PROFILE_MASK },
    body,
  });
}

export function updateUserStatus(ctx: ApiContext, id: string, status: UserStatus): Promise<User> {
  return ctx.request<Complete<SuccessBody<typeof USER, "patch">>>({
    method: "patch",
    path: USER.replace("{id}", encodeURIComponent(id)),
    query: { updateMask: "status" },
    body: { status },
  });
}

export function updateUserRole(
  ctx: ApiContext,
  id: string,
  role: Exclude<Role, "owner">,
): Promise<User> {
  return ctx.request<Complete<SuccessBody<typeof USER, "patch">>>({
    method: "patch",
    path: USER.replace("{id}", encodeURIComponent(id)),
    query: { updateMask: "role" },
    body: { role },
  });
}

export function transferOwnership(
  ctx: ApiContext,
  id: string,
  expectedVersion?: string,
): Promise<void> {
  return ctx.request<void>({
    method: "post",
    path: TRANSFER.replace("{id}", encodeURIComponent(id)),
    body: { expectedVersion },
  });
}

export function purgeUser(ctx: ApiContext, id: string, confirmUsername: string): Promise<void> {
  return ctx.request<void>({
    method: "post",
    path: PURGE.replace("{id}", encodeURIComponent(id)),
    body: { confirmUsername },
  });
}
