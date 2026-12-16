import type { Present, RequestBody, ResponseBody, Schema } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import type { PublicSettings, Setting, SettingKey, SettingsValueMap } from "../types";

const PUBLIC = "/api/v1/public-settings" as const;
const SETTING = "/api/v1/settings/{id}" as const;
const MERGE = "/api/v1/settings/{id}:merge" as const;
const RECONCILE = "/api/v1/settings/{id}:reconcile" as const;

export type SettingWithValue<K extends SettingKey> = Setting & { value: SettingsValueMap[K] };

export interface UpdateSettingsOptions {
  clearSecret?: boolean;
  clearSecrets?: string[];
}

export async function getPublicSettings(ctx: ApiContext): Promise<PublicSettings> {
  return (await ctx.request<ResponseBody<typeof PUBLIC, "get">>({
    method: "get",
    path: PUBLIC,
  })) as PublicSettings;
}

export async function getSettings<K extends SettingKey>(
  ctx: ApiContext,
  key: K,
): Promise<SettingWithValue<K>> {
  const response = await ctx.request<ResponseBody<typeof SETTING, "get">>({
    method: "get",
    path: SETTING.replace("{id}", encodeURIComponent(key)),
  });
  return { ...(response as Setting), value: settingsValue<K>(response) };
}

export async function updateSettings<K extends SettingKey>(
  ctx: ApiContext,
  key: K,
  patch: Partial<SettingsValueMap[K]>,
  options: UpdateSettingsOptions = {},
): Promise<SettingWithValue<K>> {
  const body = {
    id: key,
    payload: patch,
    clearSecrets: options.clearSecrets,
  } satisfies RequestBody<typeof MERGE, "post">;
  const response = await ctx.request<ResponseBody<typeof MERGE, "post">>({
    method: "post",
    path: MERGE.replace("{id}", encodeURIComponent(key)),
    body,
  });
  return { ...(response as Setting), value: settingsValue<K>(response) };
}

export async function reconcileSettings<K extends SettingKey>(
  ctx: ApiContext,
  key: K,
): Promise<SettingWithValue<K>> {
  const body = { id: key } satisfies RequestBody<typeof RECONCILE, "post">;
  const response = await ctx.request<ResponseBody<typeof RECONCILE, "post">>({
    method: "post",
    path: RECONCILE.replace("{id}", encodeURIComponent(key)),
    body,
  });
  return { ...(response as Setting), value: settingsValue<K>(response) };
}

/**
 * The admin settings endpoints carry google.protobuf.Struct. This is the only
 * place the untyped value is narrowed, and the caller chooses the key.
 */
function settingsValue<K extends SettingKey>(raw: Schema<"Setting">): SettingsValueMap[K] {
  const setting = raw as Present<Schema<"Setting">>;
  return setting.payload as unknown as SettingsValueMap[K];
}
