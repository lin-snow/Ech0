// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

// Domain types derived from the generated OpenAPI schema. The gateway emits
// every default value (EmitDefaultValues), so response fields are always
// present; Present<> turns the generator's optional properties into required
// ones and drops undefined.

import type { components } from './schema'

type Schema = components['schemas']
type Present<T> = { [K in keyof T]-?: Exclude<T[K], undefined> }

export type EchoFile = Present<Schema['EchoFile']> & {
  file?: StoredFile
}

export type Echo = Omit<Present<Schema['Echo']>, 'extension' | 'echoFiles'> & {
  echoFiles: EchoFile[]
  extension?: EchoExtensionDraft | null
}
export type EchoInput = Present<Schema['EchoInput']>
export type EchoExtensionInput = Present<Schema['EchoExtensionInput']>
export type EchoFileInput = Present<Schema['EchoFileInput']>
export type Tag = Present<Schema['Tag']>
export type ReactionCount = Present<Schema['ReactionCount']>
export type ReactionEmoji = Present<Schema['ReactionEmoji']>
export type EchoVisibilityFilter = 'all' | 'public' | 'protected' | 'private'
export type ReactionKey = 'like' | 'heart' | 'haha' | 'wow' | 'sad' | 'cry' | 'party'
export type Layout = 'waterfall' | 'grid' | 'horizontal' | 'carousel' | 'stack' | 'none'

/** The typed rich card the client attaches to an Echo. Payload stays client-owned. */
export type EchoExtensionDraft =
  | { type: 'music'; payload: { url: string } }
  | { type: 'video'; payload: { videoId: string } }
  | { type: 'github_project'; payload: { repoUrl: string } }
  | { type: 'website'; payload: { title: string; site: string } }
  | {
      type: 'location'
      payload: { placeholder: string; latitude: number; longitude: number }
    }
  | { type: 'tweet'; payload: { url: string; username: string; statusId: string } }

export type User = Present<Schema['User']>
export type Session = Omit<Present<Schema['Session']>, 'user'> & { user: User }
export type Credential = Present<Schema['Credential']>
/** The hand-written /auth/methods map reports CAPTCHA per protected form. */
export interface CaptchaPolicy {
  enabled: boolean
  protectLogin: boolean
  protectRegister: boolean
}

export type AuthMethods = Present<Schema['AuthMethods']> & { captcha: CaptchaPolicy }
export type OAuthProvider = Present<Schema['OAuthProvider']>
export type Role = 'owner' | 'admin' | 'member'
export type UserStatus = 'active' | 'disabled'
export type Visibility = 'public' | 'protected' | 'private'

export type StoredFile = Present<Schema['File']>
export type Webhook = Present<Schema['Webhook']>
export type Comment = Present<Schema['Comment']>
export type AdminComment = Omit<Present<Schema['AdminComment']>, 'comment'> & {
  comment: Comment
}
export type CommentForm = Present<Schema['CommentForm']>
export type CommentInput = Present<Schema['CommentInput']>
export type CommentStatus = 'pending' | 'approved' | 'rejected'
export type BatchCommentAction = 'approve' | 'reject' | 'delete'
export type PublicSettings = Present<Schema['PublicSettings']>

/** A settings group: revision metadata plus an untyped value object. */
export type SettingGroup = Omit<Present<Schema['SettingGroup']>, 'value'> & {
  value: Record<string, unknown>
}

/** One file as the hand-written HTTP layer returns it (snake_case, numeric size). */
export interface Ech0File {
  id: string
  kind: 'managed' | 'linked'
  name: string
  size: number
  contentType: string
  url: string
  etag: string
  createdAt: string
}

/** Cursor request for Echo, File and User collections. */
export interface PageQuery {
  pageSize?: number
  pageToken?: string
}

// Settings value shapes. The admin endpoints carry google.protobuf.Struct, so
// these interfaces mirror the Go structs' JSON tags exactly (snake_case).
export interface SystemSettings {
  site_title: string
  server_name: string
  server_url: string
  logo_file_id: string
  allow_register: boolean
  locale: string
  icp: string
  footer: string
  meting_api: string
  custom_css: string
  custom_js: string
  privacy_policy: string
  show_privacy_footer: boolean
  enable_agent_discovery: boolean
}

export interface StorageSettings {
  enabled: boolean
  endpoint: string
  region: string
  bucket: string
  access_key: string
  secret_key: string
  use_ssl: boolean
  force_path_style: boolean
}

export interface OAuth2Settings {
  enabled: boolean
  provider: string
  client_id: string
  client_secret: string
  auth_url: string
  token_url: string
  userinfo_url: string
  redirect_url: string
  scopes: string[]
  is_oidc: boolean
  issuer: string
  jwks_url: string
}

export interface PasskeySettings {
  enabled: boolean
  rp_display_name: string
  rp_id: string
  rp_origins: string[]
}

export interface CaptchaSettings {
  enabled: boolean
  protect_login: boolean
  protect_register: boolean
  protect_comment: boolean
  difficulty: number
}

export interface CommentSettings {
  enabled: boolean
  require_approval: boolean
  email_notify_enabled: boolean
  smtp_host: string
  smtp_port: number
  smtp_username: string
  smtp_password: string
  smtp_from: string
  smtp_tls: boolean
}

export interface AgentSettings {
  enabled: boolean
  provider: string
  base_url: string
  api_key: string
  model: string
  system_prompt: string
}

export interface EmbeddingSettings {
  enabled: boolean
  provider: string
  base_url: string
  api_key: string
  model: string
  dimensions: number
}

export interface SnapshotSettings {
  enabled: boolean
  cron: string
  retention: number
  target: string
}

export type SettingKey =
  | 'setting.system'
  | 'setting.storage'
  | 'setting.auth.oauth2'
  | 'setting.auth.passkey'
  | 'setting.auth.captcha'
  | 'setting.comment'
  | 'setting.agent'
  | 'setting.embedding'
  | 'setting.snapshot'

export interface SettingsValueMap {
  'setting.system': SystemSettings
  'setting.storage': StorageSettings
  'setting.auth.oauth2': OAuth2Settings
  'setting.auth.passkey': PasskeySettings
  'setting.auth.captcha': CaptchaSettings
  'setting.comment': CommentSettings
  'setting.agent': AgentSettings
  'setting.embedding': EmbeddingSettings
  'setting.snapshot': SnapshotSettings
}
