import type { Present, RequestBody, ResponseBody, Schema } from "@ech0/api-contract";
import type { ApiContext } from "../http/types";
import { isUnauthorized } from "../http/errors";
import type { AuthMethods, Credential, Session, User } from "../types";

const REGISTER = "/api/v1/auth/register" as const;
const LOGIN = "/api/v1/auth/login" as const;
const LOGOUT = "/api/v1/auth/logout" as const;
const SESSION = "/api/v1/auth/session" as const;
const PASSWORD = "/api/v1/auth/password" as const;
const REAUTH = "/api/v1/auth/reauth" as const;
const REAUTH_PASSKEY_BEGIN = "/api/v1/auth/reauth/passkey:begin" as const;
const REAUTH_PASSKEY_FINISH = "/api/v1/auth/reauth/passkey:finish" as const;
const CREDENTIALS = "/api/v1/auth/credentials" as const;
const CREDENTIAL = "/api/v1/auth/credentials/{id}" as const;
const TOKENS = "/api/v1/auth/tokens" as const;
const METHODS = "/api/v1/auth/methods" as const;
const PASSKEY_REGISTER_BEGIN = "/api/v1/auth/passkey/register:begin" as const;
const PASSKEY_REGISTER_FINISH = "/api/v1/auth/passkey/register:finish" as const;
const PASSKEY_LOGIN_BEGIN = "/api/v1/auth/passkey/login:begin" as const;
const PASSKEY_LOGIN_FINISH = "/api/v1/auth/passkey/login:finish" as const;
const DEVICE_START = "/api/v1/auth/device:start" as const;
const DEVICE_POLL = "/api/v1/auth/device:poll" as const;
const DEVICE_APPROVE = "/api/v1/auth/device:approve" as const;
const PASSKEYS = "/api/v1/auth/passkeys" as const;
const PASSKEY = "/api/v1/auth/passkeys/{id}" as const;
const IDENTITIES = "/api/v1/auth/identities" as const;
const IDENTITY = "/api/v1/auth/identities/{id}" as const;

export interface RegisterInput {
  username: string;
  password: string;
  email?: string;
  locale?: string;
  timezone?: string;
  captchaToken?: string;
}

export interface LoginInput {
  username: string;
  password: string;
  captchaToken?: string;
}

export interface ReauthInput {
  password: string;
}

export interface CreateTokenResult {
  token: string;
  credential: Credential;
}

export interface PasskeyCeremony {
  ceremonyId: string;
  options: Record<string, unknown>;
}

export interface DeviceAuthorization {
  deviceCode: string;
  userCode: string;
  verificationUri: string;
  expiresIn: number;
  interval: number;
}

export interface Passkey {
  id: string;
  name: string;
  createdAt: string;
  lastUsedAt?: string;
  backupState: boolean;
  compromised: boolean;
}

export interface DeviceToken {
  status: string;
  token?: string;
  credential?: Credential;
  retryAfter?: number;
}

/** A provider account bound to the user, as the settings list shows it. */
export interface Identity {
  id: string;
  provider: string;
  createdAt: string;
}

export async function register(ctx: ApiContext, input: RegisterInput): Promise<Session> {
  const body = input satisfies RequestBody<typeof REGISTER, "post">;
  const response = await ctx.request<ResponseBody<typeof REGISTER, "post">>({
    method: "post",
    path: REGISTER,
    body,
  });
  return sessionView(response.session);
}

export async function login(ctx: ApiContext, input: LoginInput): Promise<Session> {
  const body = input satisfies RequestBody<typeof LOGIN, "post">;
  const response = await ctx.request<ResponseBody<typeof LOGIN, "post">>({
    method: "post",
    path: LOGIN,
    body,
  });
  return sessionView(response.session);
}

export function logout(ctx: ApiContext): Promise<void> {
  return ctx.request<void>({ method: "post", path: LOGOUT });
}

export async function session(ctx: ApiContext): Promise<Session | null> {
  try {
    const response = await ctx.request<ResponseBody<typeof SESSION, "get">>({
      method: "get",
      path: SESSION,
      skipUnauthorizedHandler: true,
    });
    return sessionView(response.session);
  } catch (error) {
    if (isUnauthorized(error)) return null;
    throw error;
  }
}

export async function changePassword(
  ctx: ApiContext,
  currentPassword: string,
  newPassword: string,
): Promise<Session> {
  const body = { currentPassword, newPassword } satisfies RequestBody<typeof PASSWORD, "post">;
  const response = await ctx.request<ResponseBody<typeof PASSWORD, "post">>({
    method: "post",
    path: PASSWORD,
    body,
  });
  return sessionView(response.session);
}

export async function reauth(ctx: ApiContext, input: ReauthInput): Promise<Session> {
  const body = input satisfies RequestBody<typeof REAUTH, "post">;
  const response = await ctx.request<ResponseBody<typeof REAUTH, "post">>({
    method: "post",
    path: REAUTH,
    body,
  });
  return sessionView(response.session);
}

export async function beginPasskeyReauth(ctx: ApiContext): Promise<PasskeyCeremony> {
  const response = await ctx.request<ResponseBody<typeof REAUTH_PASSKEY_BEGIN, "post">>({
    method: "post",
    path: REAUTH_PASSKEY_BEGIN,
  });
  return { ceremonyId: response.ceremony, options: response.options };
}

export async function finishPasskeyReauth(
  ctx: ApiContext,
  ceremony: string,
  credential: unknown,
): Promise<Session> {
  const response = await ctx.request<ResponseBody<typeof REAUTH_PASSKEY_FINISH, "post">>({
    method: "post",
    path: REAUTH_PASSKEY_FINISH,
    query: { ceremony },
    body: credential,
  });
  return sessionView(response.session);
}

export interface CredentialsPage {
  items: Credential[];
  currentId: string;
}

export function listCredentials(ctx: ApiContext): Promise<CredentialsPage> {
  return ctx
    .request<ResponseBody<typeof CREDENTIALS, "get">>({ method: "get", path: CREDENTIALS })
    .then((response) => ({ items: response.items ?? [], currentId: response.currentId ?? "" }));
}

export async function createToken(
  ctx: ApiContext,
  input: { name: string; scopes?: string[]; audience?: string; expiresInDays?: number },
): Promise<CreateTokenResult> {
  const body = input satisfies RequestBody<typeof TOKENS, "post">;
  return ctx.request<ResponseBody<typeof TOKENS, "post">>({ method: "post", path: TOKENS, body });
}

export function revokeCredential(ctx: ApiContext, id: string): Promise<void> {
  return ctx.request<void>({
    method: "delete",
    path: CREDENTIAL.replace("{id}", encodeURIComponent(id)),
  });
}

export async function listAuthMethods(ctx: ApiContext): Promise<AuthMethods> {
  const response = await ctx.request<ResponseBody<typeof METHODS, "get">>({
    method: "get",
    path: METHODS,
  });
  return response.methods;
}

export async function beginPasskeyRegistration(ctx: ApiContext): Promise<PasskeyCeremony> {
  const response = await ctx.request<ResponseBody<typeof PASSKEY_REGISTER_BEGIN, "post">>({
    method: "post",
    path: PASSKEY_REGISTER_BEGIN,
  });
  return { ceremonyId: response.ceremony, options: response.options };
}

export function finishPasskeyRegistration(
  ctx: ApiContext,
  ceremony: string,
  credential: unknown,
  name?: string,
): Promise<void> {
  return ctx.request<void>({
    method: "post",
    path: PASSKEY_REGISTER_FINISH,
    query: { ceremony, ...(name ? { name } : {}) },
    body: credential,
  });
}

export async function beginPasskeyLogin(
  ctx: ApiContext,
  username: string,
  options: { conditional?: boolean } = {},
): Promise<PasskeyCeremony> {
  const body = { username, conditional: options.conditional === true } satisfies RequestBody<
    typeof PASSKEY_LOGIN_BEGIN,
    "post"
  >;
  const response = await ctx.request<ResponseBody<typeof PASSKEY_LOGIN_BEGIN, "post">>({
    method: "post",
    path: PASSKEY_LOGIN_BEGIN,
    body,
  });
  return { ceremonyId: response.ceremony, options: response.options };
}

export async function finishPasskeyLogin(
  ctx: ApiContext,
  ceremony: string,
  credential: unknown,
): Promise<Session> {
  const response = await ctx.request<ResponseBody<typeof PASSKEY_LOGIN_FINISH, "post">>({
    method: "post",
    path: PASSKEY_LOGIN_FINISH,
    query: { ceremony },
    body: credential,
  });
  return sessionView(response.session);
}

export function startDeviceAuthorization(ctx: ApiContext): Promise<DeviceAuthorization> {
  return ctx.request<ResponseBody<typeof DEVICE_START, "post">>({
    method: "post",
    path: DEVICE_START,
  });
}

export function pollDeviceToken(ctx: ApiContext, deviceCode: string): Promise<DeviceToken> {
  const body = { deviceCode } satisfies RequestBody<typeof DEVICE_POLL, "post">;
  return ctx.request<ResponseBody<typeof DEVICE_POLL, "post">>({
    method: "post",
    path: DEVICE_POLL,
    body,
  });
}

export function approveDevice(ctx: ApiContext, userCode: string): Promise<void> {
  const body = { userCode } satisfies RequestBody<typeof DEVICE_APPROVE, "post">;
  return ctx.request<void>({ method: "post", path: DEVICE_APPROVE, body });
}

export async function listPasskeys(ctx: ApiContext): Promise<Passkey[]> {
  const response = await ctx.request<ResponseBody<typeof PASSKEYS, "get">>({
    method: "get",
    path: PASSKEYS,
  });
  return response.items ?? [];
}

export function renamePasskey(ctx: ApiContext, id: string, name: string): Promise<void> {
  return ctx.request<void>({
    method: "patch",
    path: PASSKEY.replace("{id}", encodeURIComponent(id)),
    body: { name },
  });
}

export function deletePasskey(ctx: ApiContext, id: string): Promise<void> {
  return ctx.request<void>({
    method: "delete",
    path: PASSKEY.replace("{id}", encodeURIComponent(id)),
  });
}

export async function listIdentities(ctx: ApiContext): Promise<Identity[]> {
  const response = await ctx.request<ResponseBody<typeof IDENTITIES, "get">>({
    method: "get",
    path: IDENTITIES,
  });
  return response.items ?? [];
}

export function unlinkIdentity(ctx: ApiContext, id: string): Promise<void> {
  return ctx.request<void>({
    method: "delete",
    path: IDENTITY.replace("{id}", encodeURIComponent(id)),
  });
}

/** Auth endpoints return the public identity shape: createdAt, lowercase timezone. */
function authUserView(raw: Schema<"AuthUser">): User {
  const user = raw as Present<Schema<"AuthUser">>;
  return {
    id: user.id,
    username: user.username,
    nickname: user.nickname,
    email: user.email,
    role: user.role as User["role"],
    status: user.status as User["status"],
    avatarFileId: user.avatarFileId,
    locale: user.locale,
    timeZone: user.timezone,
    createTime: user.createdAt,
    updateTime: user.updatedAt,
    version: String(user.version),
  };
}

function sessionView(raw: Schema<"Session">): Session {
  const session = raw as Present<Schema<"Session">>;
  return { ...session, user: authUserView(session.user) };
}
