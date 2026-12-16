import type { Complete, RequestBody, SuccessBody } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import { ApiError } from "../http/errors";
import type { Webhook as WebhookView } from "../types";

export type { WebhookView };
import type { PageResult } from "./echoes";

const WEBHOOKS = "/api/v1/webhooks" as const;
const WEBHOOK = "/api/v1/webhooks/{id}" as const;
const REGISTER = "/api/v1/webhooks:registerWebhook" as const;
const TEST = "/api/v1/webhooks/{id}:test" as const;
const ROTATE = "/api/v1/webhooks/{id}:rotateSecret" as const;
const REPLACEMENT_MASK = "label,url,events,enabled";

export interface WebhookInput {
  label: string;
  url: string;
  events: string[];
  enabled: boolean;
}

export interface CreateWebhookResult {
  webhook: WebhookView;
  secret: string;
}

function secretOf(secret: string | undefined): string {
  if (!secret)
    throw new ApiError("The webhook secret is missing from the response", { kind: "decode" });
  return secret;
}

export interface WebhookTestResult {
  ok: boolean;
  statusCode: number;
  latencyMs?: number;
  error?: string;
}

export async function listWebhooks(
  ctx: ApiContext,
  page: { pageSize?: number; pageToken?: string } = {},
): Promise<PageResult<WebhookView>> {
  const response = await ctx.request<Complete<SuccessBody<typeof WEBHOOKS, "get">>>({
    method: "get",
    path: WEBHOOKS,
    query: { pageSize: page.pageSize, pageToken: page.pageToken },
  });
  return { items: response.webhooks, nextPageToken: "" };
}

export async function createWebhook(
  ctx: ApiContext,
  input: WebhookInput,
): Promise<CreateWebhookResult> {
  const body = {
    webhook: {
      url: input.url,
      events: input.events,
      enabled: input.enabled,
      label: input.label,
    },
  } satisfies RequestBody<typeof REGISTER, "post">;
  const response = await ctx.request<Complete<SuccessBody<typeof REGISTER, "post">>>({
    method: "post",
    path: REGISTER,
    body,
  });
  if (!response.webhook)
    throw new ApiError("The webhook is missing from the response", { kind: "decode" });
  return { webhook: response.webhook, secret: secretOf(response.secret) };
}

export function updateWebhook(
  ctx: ApiContext,
  id: string,
  input: WebhookInput,
): Promise<WebhookView> {
  const body = {
    label: input.label,
    url: input.url,
    events: input.events,
    enabled: input.enabled,
  } satisfies RequestBody<typeof WEBHOOK, "patch">;
  return ctx.request<Complete<SuccessBody<typeof WEBHOOK, "patch">>>({
    method: "patch",
    path: WEBHOOK.replace("{id}", encodeURIComponent(id)),
    query: { updateMask: REPLACEMENT_MASK },
    body,
  });
}

export function deleteWebhook(ctx: ApiContext, id: string): Promise<void> {
  return ctx.request<void>({
    method: "delete",
    path: WEBHOOK.replace("{id}", encodeURIComponent(id)),
  });
}

export async function testWebhook(ctx: ApiContext, id: string): Promise<WebhookTestResult> {
  const response = await ctx.request<Complete<SuccessBody<typeof TEST, "post">>>({
    method: "post",
    path: TEST.replace("{id}", encodeURIComponent(id)),
  });
  const seconds = Number(response.latency?.replace("s", "") ?? 0);
  return {
    ok: response.ok ?? false,
    statusCode: response.statusCode ?? 0,
    latencyMs: Number.isFinite(seconds) ? Math.round(seconds * 1000) : undefined,
    error: response.errorMessage,
  };
}

export async function rotateWebhookSecret(ctx: ApiContext, id: string): Promise<string> {
  const response = await ctx.request<Complete<SuccessBody<typeof ROTATE, "post">>>({
    method: "post",
    path: ROTATE.replace("{id}", encodeURIComponent(id)),
  });
  return secretOf(response.secret);
}
