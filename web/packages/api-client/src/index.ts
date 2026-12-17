export * from "./http/errors";
export * from "./http/transport";
export * from "./http/types";
export * from "./types";
export * from "./client";
export * as auth from "./endpoints/auth";
export * as comments from "./endpoints/comments";
export * as connect from "./endpoints/connect";
export * as echoes from "./endpoints/echoes";
export * as files from "./endpoints/files";
export * as instance from "./endpoints/instance";
export * as notifications from "./endpoints/notifications";
export * as proxy from "./endpoints/proxy";
export * as settings from "./endpoints/settings";
export * as storages from "./endpoints/storages";
export * as users from "./endpoints/users";
export * as webhooks from "./endpoints/webhooks";
export type { Webhook as WebhookView } from "./types";

export type { UploadSession, BeginUploadInput, FileUploadOptions } from "./endpoints/files";
export type {
  ConnectFeedPage,
  ConnectFeedItem,
  ConnectPeer,
  ConnectPeerError,
  ConnectProfile,
} from "./endpoints/connect";
export type { InitializeInput as InitializeInstanceInput } from "./endpoints/instance";
export type {
  CredentialsPage,
  Identity,
  Passkey,
  PasskeyCeremony,
  RegisterInput,
} from "./endpoints/auth";
export type { TagPage } from "./endpoints/echoes";
export type { CurrentUserInput } from "./endpoints/users";
export type { SettingWithValue } from "./endpoints/settings";
export type {
  NotificationQuery,
  NotificationPage,
  ConfigureNotificationPreferenceInput,
} from "./endpoints/notifications";
