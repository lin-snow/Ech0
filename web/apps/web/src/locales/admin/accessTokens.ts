import type { DeepStringify } from "../type";

const en = {
  title: "Access tokens",
  empty: "No credentials yet.",
  fields: {
    scopes: "Scopes",
    audience: "Audience",
    identifier: "Identifier",
    created: "Created",
    lastUsed: "Last used",
    expires: "Expires",
  },
  kinds: {
    session: "Session",
    token: "Token",
  },
  status: {
    active: "Active",
    current: "In use",
    expired: "Expired",
  },
  neverExpires: "No expiry",
  neverUsed: "Never used",
  noScopes: "No scopes",
  anyAudience: "Any audience",
  revoke: {
    action: "Revoke",
    title: "Revoke this credential?",
    description: "{{name}} will stop working immediately. This cannot be undone.",
    pending: "Revoking…",
    currentHint: "The credential you are using now cannot be revoked here.",
  },
  create: {
    action: "Create access token",
    title: "Create an access token",
    description:
      "Tokens call the API as you. Only a hash is stored; the secret leaves the server once.",
    name: "Token name",
    nameHint: "A name that makes this token easy to recognize.",
    namePlaceholder: "Backup script",
    scopes: "Scopes",
    scopesHint: "Add each grant separately. At least one is required.",
    scopesPlaceholder: "Add a scope",
    audience: "Audience",
    audienceHint:
      "The MCP endpoint accepts only a token whose audience is this instance's /mcp address.",
    audienceApi: "REST API (default)",
    audienceMcp: "MCP server",
    expiresInDays: "Expires in (days)",
    expiresHint:
      "A whole number from 1 to 365. Defaults to 30; the server has no never-expire setting.",
    expiresPlaceholder: "30",
    submit: "Create token",
    submitting: "Creating…",
  },
  secret: {
    title: "Access token created",
    description:
      "Copy it now and keep it safe. The full token is shown only when it is created and cannot be viewed again.",
    label: "Token",
    copy: "Copy",
    copied: "Copied",
    copyFailedTitle: "Could not copy",
    copyFailed: "Copy the token manually before closing this dialog.",
    warning: "Keep this token private. Anyone with it can act as you.",
    done: "Done",
  },
  toasts: {
    created: "Access token created.",
    revoked: "Credential revoked.",
  },
  errors: {
    nameRequired: "A name is required.",
    scopesRequired: "At least one scope is required.",
    expiresInvalid: "Use a whole number between 1 and 365.",
  },
};

export type AdminAccessTokensMessages = DeepStringify<typeof en>;

const zh: AdminAccessTokensMessages = {
  title: "访问令牌",
  empty: "还没有凭据。",
  fields: {
    scopes: "权限范围",
    audience: "受众",
    identifier: "标识",
    created: "创建时间",
    lastUsed: "最近使用时间",
    expires: "过期时间",
  },
  kinds: {
    session: "会话",
    token: "令牌",
  },
  status: {
    active: "有效",
    current: "当前使用",
    expired: "已过期",
  },
  neverExpires: "长期有效",
  neverUsed: "从未使用",
  noScopes: "无权限范围",
  anyAudience: "任意受众",
  revoke: {
    action: "撤销",
    title: "撤销此凭据？",
    description: "{{name}} 将立即失效，且无法恢复。",
    pending: "正在撤销…",
    currentHint: "当前正在使用的凭据不能在此撤销。",
  },
  create: {
    action: "创建访问令牌",
    title: "创建访问令牌",
    description: "令牌可以代表你调用 API。数据库只保存哈希，完整令牌仅在创建时离开服务端一次。",
    name: "令牌名称",
    nameHint: "为令牌设置便于识别的名称。",
    namePlaceholder: "备份脚本",
    scopes: "权限范围",
    scopesHint: "逐项添加权限范围，至少填写一项。",
    scopesPlaceholder: "添加权限范围",
    audience: "受众",
    audienceHint: "MCP 端点只接受受众为本实例 /mcp 地址的令牌。",
    audienceApi: "REST API（默认）",
    audienceMcp: "MCP 服务器",
    expiresInDays: "过期时间（天）",
    expiresHint: "1 到 365 之间的整数，默认 30 天；服务端暂不支持永不过期。",
    expiresPlaceholder: "30",
    submit: "创建令牌",
    submitting: "正在创建…",
  },
  secret: {
    title: "访问令牌已创建",
    description: "请立即复制并妥善保存，完整令牌仅在创建时显示，之后无法再次查看。",
    label: "令牌",
    copy: "复制",
    copied: "已复制",
    copyFailedTitle: "复制失败",
    copyFailed: "请在关闭此对话框前手动复制令牌。",
    warning: "请妥善保管此令牌。任何持有者都可以代表你操作。",
    done: "完成",
  },
  toasts: {
    created: "访问令牌已创建。",
    revoked: "凭据已撤销。",
  },
  errors: {
    nameRequired: "请填写名称。",
    scopesRequired: "请至少填写一项权限范围。",
    expiresInvalid: "请填写 1 到 365 之间的整数。",
  },
};

export const adminAccessTokens = { en, zh };
