import { createHttpTransport } from "./http/transport";
import type { ApiTransport, HttpTransportOptions, UnauthorizedHandler } from "./http/types";
import type {
  AuthMethods,
  Comment,
  CommentForm,
  CommentStatus,
  Ech0File,
  Echo,
  EchoDraft,
  EchoLikePage,
  EchoQuery,
  FileMetaPayload,
  Instance,
  LivePhotoFamily,
  LivePhotoVerdict,
  Notification,
  NotificationPreference,
  ProxyPolicy,
  PublicSettings,
  ReactionCount,
  ReactionEmoji,
  ReactionKey,
  Session,
  SettingKey,
  SettingsValueMap,
  StorageMount,
  Tag,
  User,
  UserStatus,
} from "./types";
import * as auth from "./endpoints/auth";
import * as comments from "./endpoints/comments";
import * as connect from "./endpoints/connect";
import * as echoes from "./endpoints/echoes";
import * as files from "./endpoints/files";
import * as instance from "./endpoints/instance";
import * as notifications from "./endpoints/notifications";
import * as proxy from "./endpoints/proxy";
import * as settings from "./endpoints/settings";
import * as storages from "./endpoints/storages";
import * as users from "./endpoints/users";
import * as webhooks from "./endpoints/webhooks";
import { fileContentURL } from "./endpoints/files";
import type { PageResult } from "./endpoints/echoes";

export interface ApiClientOptions extends HttpTransportOptions {
  transport?: ApiTransport;
}

export interface AuthApi {
  register(input: auth.RegisterInput): Promise<Session>;
  login(input: auth.LoginInput): Promise<Session>;
  logout(): Promise<void>;
  session(): Promise<Session | null>;
  changePassword(currentPassword: string, newPassword: string): Promise<Session>;
  reauth(input: auth.ReauthInput): Promise<Session>;
  beginPasskeyReauth(): Promise<auth.PasskeyCeremony>;
  finishPasskeyReauth(ceremony: string, credential: unknown): Promise<Session>;
  listCredentials(): Promise<auth.CredentialsPage>;
  createToken(input: {
    name: string;
    scopes?: string[];
    audience?: string;
    expiresInDays?: number;
  }): Promise<auth.CreateTokenResult>;
  revokeCredential(id: string): Promise<void>;
  listAuthMethods(): Promise<AuthMethods>;
  beginPasskeyRegistration(): Promise<auth.PasskeyCeremony>;
  finishPasskeyRegistration(ceremony: string, credential: unknown, name?: string): Promise<void>;
  beginPasskeyLogin(
    username: string,
    options?: { conditional?: boolean },
  ): Promise<auth.PasskeyCeremony>;
  finishPasskeyLogin(ceremony: string, credential: unknown): Promise<Session>;
  startDeviceAuthorization(): Promise<auth.DeviceAuthorization>;
  pollDeviceToken(deviceCode: string): Promise<auth.DeviceToken>;
  approveDevice(userCode: string): Promise<void>;
  listPasskeys(): Promise<auth.Passkey[]>;
  renamePasskey(id: string, name: string): Promise<void>;
  deletePasskey(id: string): Promise<void>;
  listIdentities(): Promise<auth.Identity[]>;
  unlinkIdentity(id: string): Promise<void>;
}

export interface EchoesApi {
  list(query?: EchoQuery): Promise<echoes.EchoPage>;
  create(draft: EchoDraft): Promise<Echo>;
  get(id: string): Promise<Echo>;
  update(id: string, draft: EchoDraft, version: string): Promise<Echo>;
  remove(id: string): Promise<void>;
  publish(id: string): Promise<Echo>;
  unpublish(id: string): Promise<Echo>;
  setCover(id: string, fileId: string): Promise<Echo>;
  attachFile(
    id: string,
    input: { fileId: string; position: number; expectedVersion?: string },
  ): Promise<Echo>;
  detachFile(id: string, input: { fileId: string; expectedVersion?: string }): Promise<Echo>;
  random(): Promise<Echo>;
  addReaction(id: string, reaction: ReactionKey): Promise<ReactionCount[]>;
  removeReaction(id: string, reaction: ReactionKey): Promise<ReactionCount[]>;
  reactionCatalog(): Promise<ReactionEmoji[]>;
  like(id: string): Promise<Echo>;
  unlike(id: string): Promise<Echo>;
  listLikes(id: string, query?: { pageSize?: number; pageToken?: string }): Promise<EchoLikePage>;
  listTags(): Promise<echoes.TagPage>;
  createTag(label: string): Promise<Tag>;
  deleteTag(id: string): Promise<void>;
}

export interface CommentsApi {
  listForEcho(
    echoId: string,
    page?: { pageSize?: number; pageToken?: string },
  ): Promise<PageResult<Comment>>;
  list(page?: { pageSize?: number; pageToken?: string }): Promise<PageResult<Comment>>;
  listAdmin(query?: comments.AdminCommentQuery): Promise<PageResult<Comment>>;
  getForm(echoId: string): Promise<CommentForm>;
  create(input: comments.CommentInput): Promise<Comment>;
  updateStatus(id: string, status: CommentStatus, version?: string): Promise<Comment>;
  updatePinned(id: string, pinned: boolean, version?: string): Promise<Comment>;
  remove(id: string): Promise<void>;
  batchUpdate(action: "approve" | "reject" | "delete", ids: string[]): Promise<void>;
}

export interface FilesApi {
  list(query?: {
    pageSize?: number;
    pageToken?: string;
    search?: string;
    status?: string;
  }): Promise<PageResult<Ech0File>>;
  get(id: string): Promise<Ech0File>;
  rename(id: string, name: string): Promise<Ech0File>;
  setAlt(id: string, alt: string): Promise<Ech0File>;
  setMeta(id: string, meta: FileMetaPayload): Promise<Ech0File>;
  remove(id: string): Promise<void>;
  createLink(input: {
    name?: string;
    url: string;
    contentType?: string;
    alt?: string;
  }): Promise<Ech0File>;
  analyzeLivePhoto(family: LivePhotoFamily, fileIds: string[]): Promise<LivePhotoVerdict>;
  beginUpload(input: files.BeginUploadInput): Promise<files.UploadSession>;
  uploadStatus(uploadId: string): Promise<files.UploadSession>;
  appendChunk(
    uploadId: string,
    offset: number,
    chunk: Blob,
    signal?: AbortSignal,
  ): Promise<files.UploadSession>;
  completeUpload(uploadId: string): Promise<Ech0File>;
  abortUpload(uploadId: string): Promise<void>;
  upload(files: File[], options?: files.FileUploadOptions): Promise<Ech0File[]>;
  contentURL(id: string, version?: string): string;
}

export interface UsersApi {
  list(page?: { pageSize?: number; pageToken?: string }): Promise<PageResult<User>>;
  updateCurrent(input: users.CurrentUserInput): Promise<User>;
  updateStatus(id: string, status: UserStatus): Promise<User>;
  updateRole(id: string, role: Exclude<User["role"], "owner">): Promise<User>;
  transferOwnership(id: string, expectedVersion?: string): Promise<void>;
  purge(id: string, confirmUsername: string): Promise<void>;
}

export interface WebhooksApi {
  list(page?: { pageSize?: number; pageToken?: string }): Promise<PageResult<webhooks.WebhookView>>;
  create(input: webhooks.WebhookInput): Promise<webhooks.CreateWebhookResult>;
  update(id: string, input: webhooks.WebhookInput): Promise<webhooks.WebhookView>;
  remove(id: string): Promise<void>;
  test(id: string): Promise<webhooks.WebhookTestResult>;
  rotateSecret(id: string): Promise<string>;
}

export interface ConnectApi {
  profile(): Promise<connect.ConnectProfile>;
  listPeers(): Promise<connect.ConnectPeer[]>;
  addPeer(url: string): Promise<connect.ConnectPeer>;
  removePeer(id: string): Promise<void>;
  probePeer(id: string): Promise<connect.ConnectPeer>;
  feed(page?: { pageSize?: number; pageToken?: string }): Promise<connect.ConnectFeedPage>;
}

export interface SettingsApi {
  public(): Promise<PublicSettings>;
  get<K extends SettingKey>(key: K): Promise<settings.SettingWithValue<K>>;
  update<K extends SettingKey>(
    key: K,
    patch: Partial<SettingsValueMap[K]>,
    options?: settings.UpdateSettingsOptions,
  ): Promise<settings.SettingWithValue<K>>;
  reconcile<K extends SettingKey>(key: K): Promise<settings.SettingWithValue<K>>;
}

export interface ProxyApi {
  policy(): Promise<ProxyPolicy>;
}

export interface StoragesApi {
  list(): Promise<StorageMount[]>;
  listUpload(): Promise<storages.UploadStorages>;
}

export interface InstanceApi {
  get(): Promise<Instance>;
  initialize(input: instance.InitializeInput): Promise<instance.InitializeResult>;
}

export interface NotificationsApi {
  query(query?: notifications.NotificationQuery): Promise<notifications.NotificationPage>;
  countUnread(): Promise<number>;
  acknowledge(id: string): Promise<Notification>;
  acknowledgeAll(): Promise<number>;
  test(): Promise<void>;
  preferences(): Promise<NotificationPreference[]>;
  configurePreference(
    input: notifications.ConfigureNotificationPreferenceInput,
  ): Promise<NotificationPreference>;
}

export interface ApiClient {
  readonly baseURL: string;
  readonly auth: AuthApi;
  readonly echoes: EchoesApi;
  readonly comments: CommentsApi;
  readonly files: FilesApi;
  readonly users: UsersApi;
  readonly webhooks: WebhooksApi;
  readonly connect: ConnectApi;
  readonly settings: SettingsApi;
  readonly storages: StoragesApi;
  readonly instance: InstanceApi;
  readonly notifications: NotificationsApi;
  readonly proxy: ProxyApi;
  setUnauthorizedHandler(handler: UnauthorizedHandler | undefined): void;
}

export function createApiClient(options: ApiClientOptions = {}): ApiClient {
  const transport = options.transport ?? createHttpTransport(options);
  const baseURL = options.baseURL ?? "";

  const authApi: AuthApi = {
    register: auth.register.bind(null, transport),
    login: auth.login.bind(null, transport),
    logout: auth.logout.bind(null, transport),
    session: auth.session.bind(null, transport),
    changePassword: auth.changePassword.bind(null, transport),
    reauth: auth.reauth.bind(null, transport),
    beginPasskeyReauth: auth.beginPasskeyReauth.bind(null, transport),
    finishPasskeyReauth: auth.finishPasskeyReauth.bind(null, transport),
    listCredentials: auth.listCredentials.bind(null, transport),
    createToken: auth.createToken.bind(null, transport),
    revokeCredential: auth.revokeCredential.bind(null, transport),
    listAuthMethods: auth.listAuthMethods.bind(null, transport),
    beginPasskeyRegistration: auth.beginPasskeyRegistration.bind(null, transport),
    finishPasskeyRegistration: auth.finishPasskeyRegistration.bind(null, transport),
    beginPasskeyLogin: auth.beginPasskeyLogin.bind(null, transport),
    finishPasskeyLogin: auth.finishPasskeyLogin.bind(null, transport),
    startDeviceAuthorization: auth.startDeviceAuthorization.bind(null, transport),
    pollDeviceToken: auth.pollDeviceToken.bind(null, transport),
    approveDevice: auth.approveDevice.bind(null, transport),
    listPasskeys: auth.listPasskeys.bind(null, transport),
    renamePasskey: auth.renamePasskey.bind(null, transport),
    deletePasskey: auth.deletePasskey.bind(null, transport),
    listIdentities: auth.listIdentities.bind(null, transport),
    unlinkIdentity: auth.unlinkIdentity.bind(null, transport),
  };

  const echoesApi: EchoesApi = {
    list: echoes.listEchos.bind(null, transport),
    create: echoes.createEcho.bind(null, transport),
    get: echoes.getEcho.bind(null, transport),
    update: echoes.updateEcho.bind(null, transport),
    remove: echoes.deleteEcho.bind(null, transport),
    publish: echoes.publishEcho.bind(null, transport),
    unpublish: echoes.unpublishEcho.bind(null, transport),
    setCover: echoes.setEchoCover.bind(null, transport),
    attachFile: echoes.attachEchoFile.bind(null, transport),
    detachFile: echoes.detachEchoFile.bind(null, transport),
    random: echoes.randomEcho.bind(null, transport),
    addReaction: echoes.addReaction.bind(null, transport),
    removeReaction: echoes.removeReaction.bind(null, transport),
    reactionCatalog: echoes.listReactionCatalog.bind(null, transport),
    like: echoes.likeEcho.bind(null, transport),
    unlike: echoes.unlikeEcho.bind(null, transport),
    listLikes: echoes.listEchoLikes.bind(null, transport),
    listTags: echoes.listTags.bind(null, transport),
    createTag: echoes.createTag.bind(null, transport),
    deleteTag: echoes.deleteTag.bind(null, transport),
  };

  const commentsApi: CommentsApi = {
    listForEcho: comments.listEchoComments.bind(null, transport),
    list: comments.listComments.bind(null, transport),
    listAdmin: comments.listAdminComments.bind(null, transport),
    getForm: comments.getCommentForm.bind(null, transport),
    create: comments.createComment.bind(null, transport),
    updateStatus: comments.updateCommentStatus.bind(null, transport),
    updatePinned: comments.updateCommentPinned.bind(null, transport),
    remove: comments.deleteComment.bind(null, transport),
    batchUpdate: comments.batchUpdateComments.bind(null, transport),
  };

  const filesApi: FilesApi = {
    list: files.listFiles.bind(null, transport),
    get: files.getFile.bind(null, transport),
    rename: files.renameFile.bind(null, transport),
    setAlt: files.setFileAlt.bind(null, transport),
    setMeta: files.setFileMeta.bind(null, transport),
    remove: files.deleteFile.bind(null, transport),
    createLink: files.createFileLink.bind(null, transport),
    analyzeLivePhoto: files.analyzeLivePhoto.bind(null, transport),
    beginUpload: files.beginUpload.bind(null, transport),
    uploadStatus: files.getUploadStatus.bind(null, transport),
    appendChunk: files.appendUploadChunk.bind(null, transport),
    completeUpload: files.completeUpload.bind(null, transport),
    abortUpload: files.abortUpload.bind(null, transport),
    upload: files.uploadFiles.bind(null, transport),
    contentURL: (id, version) => fileContentURL(baseURL, id, version),
  };

  const usersApi: UsersApi = {
    list: users.listUsers.bind(null, transport),
    updateCurrent: users.updateCurrentUser.bind(null, transport),
    updateStatus: users.updateUserStatus.bind(null, transport),
    updateRole: users.updateUserRole.bind(null, transport),
    transferOwnership: users.transferOwnership.bind(null, transport),
    purge: users.purgeUser.bind(null, transport),
  };

  const webhooksApi: WebhooksApi = {
    list: webhooks.listWebhooks.bind(null, transport),
    create: webhooks.createWebhook.bind(null, transport),
    update: webhooks.updateWebhook.bind(null, transport),
    remove: webhooks.deleteWebhook.bind(null, transport),
    test: webhooks.testWebhook.bind(null, transport),
    rotateSecret: webhooks.rotateWebhookSecret.bind(null, transport),
  };

  const connectApi: ConnectApi = {
    profile: connect.getConnectProfile.bind(null, transport),
    listPeers: connect.listConnectPeers.bind(null, transport),
    addPeer: connect.addConnectPeer.bind(null, transport),
    removePeer: connect.deleteConnectPeer.bind(null, transport),
    probePeer: connect.probeConnectPeer.bind(null, transport),
    feed: connect.listConnectFeed.bind(null, transport),
  };

  const settingsApi: SettingsApi = {
    public: settings.getPublicSettings.bind(null, transport),
    get: <K extends SettingKey>(key: K) => settings.getSettings<K>(transport, key),
    update: <K extends SettingKey>(
      key: K,
      patch: Partial<SettingsValueMap[K]>,
      options?: settings.UpdateSettingsOptions,
    ) => settings.updateSettings<K>(transport, key, patch, options),
    reconcile: <K extends SettingKey>(key: K) => settings.reconcileSettings<K>(transport, key),
  };

  const proxyApi: ProxyApi = {
    policy: proxy.getProxyPolicy.bind(null, transport),
  };

  const storagesApi: StoragesApi = {
    list: storages.listStorages.bind(null, transport),
    listUpload: storages.listUploadStorages.bind(null, transport),
  };

  const instanceApi: InstanceApi = {
    get: instance.getInstance.bind(null, transport),
    initialize: instance.initializeInstance.bind(null, transport),
  };

  const notificationsApi: NotificationsApi = {
    query: notifications.queryNotifications.bind(null, transport),
    countUnread: notifications.countUnreadNotifications.bind(null, transport),
    acknowledge: notifications.acknowledgeNotification.bind(null, transport),
    acknowledgeAll: notifications.acknowledgeAllNotifications.bind(null, transport),
    test: notifications.sendTestNotification.bind(null, transport),
    preferences: notifications.queryNotificationPreferences.bind(null, transport),
    configurePreference: notifications.configureNotificationPreference.bind(null, transport),
  };

  return {
    baseURL,
    auth: authApi,
    echoes: echoesApi,
    comments: commentsApi,
    files: filesApi,
    users: usersApi,
    webhooks: webhooksApi,
    connect: connectApi,
    settings: settingsApi,
    storages: storagesApi,
    instance: instanceApi,
    notifications: notificationsApi,
    proxy: proxyApi,
    setUnauthorizedHandler: (handler) => transport.setUnauthorizedHandler(handler),
  };
}
