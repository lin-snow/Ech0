import type { Complete, RequestBody, SuccessBody } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import { ApiError } from "../http/errors";
import type { Instance, User } from "../types";

const INSTANCE = "/api/v1/instance" as const;
const INITIALIZE = "/api/v1/instance:initialize" as const;

export interface InitializeInput {
  username: string;
  password: string;
  email?: string;
  siteTitle: string;
  serverUrl: string;
  locale: string;
  allowRegister: boolean;
}

export interface InitializeResult {
  owner: User;
  settingsApplied: boolean;
}

export async function getInstance(ctx: ApiContext): Promise<Instance> {
  return ctx.request<Complete<SuccessBody<typeof INSTANCE, "get">>>({
    method: "get",
    path: INSTANCE,
  });
}

export async function initializeInstance(
  ctx: ApiContext,
  input: InitializeInput,
): Promise<InitializeResult> {
  const body = input satisfies RequestBody<typeof INITIALIZE, "post">;
  const response = await ctx.request<Complete<SuccessBody<typeof INITIALIZE, "post">>>({
    method: "post",
    path: INITIALIZE,
    body,
  });
  if (!response.owner) {
    throw new ApiError("The instance owner is missing from the response", { kind: "decode" });
  }
  return { owner: response.owner, settingsApplied: response.settingsApplied ?? false };
}
