import type { DeepStringify } from "../type";

const en = {
  title: "Authentication",
  tabs: {
    oauth2: "Third-party login",
    passkey: "Passkey",
  },
  oauth2: {
    enabled: {
      label: "Enable third-party login",
      description: "Let visitors sign in through an OAuth 2.0 / OpenID Connect identity provider.",
    },
    autoProvision: {
      label: "Auto-create accounts",
      description:
        "Create a member account the first time someone signs in with this provider. Still requires open registration and respects the account limit.",
    },
    provider: {
      label: "Provider",
      description:
        "GitHub and Google fill the endpoints below automatically. Pick Other for anything else, then enter its identifier such as authentik or keycloak.",
      other: "Other",
      customPlaceholder: "authentik, keycloak",
      customHint: "Provider identifier used in the callback URL: {{url}}",
    },
    clientId: {
      label: "Client ID",
      description: "Issued by the provider for this application.",
    },
    clientSecret: {
      label: "Client secret",
      description: "Issued by the provider. Stored encrypted and never shown again.",
    },
    authUrl: {
      label: "Authorization URL",
      description: "Where the provider sends the user to approve sign-in.",
    },
    tokenUrl: {
      label: "Token URL",
      description: "The endpoint that exchanges the approval code for tokens.",
    },
    userinfoUrl: {
      label: "Userinfo URL",
      description: "The endpoint that returns the signed-in profile.",
    },
    redirectUrl: {
      label: "Redirect URL",
      description:
        "Register this exact URL with the provider. It follows the provider id and this origin.",
      copy: "Copy redirect URL",
      copied: "Copied",
      copyFailed: "Could not copy the URL",
    },
    scopes: {
      label: "Scopes",
      description: "Add the scopes the provider expects, for example openid or email.",
      placeholder: "Add a scope",
    },
    isOidc: {
      label: "OpenID Connect",
      description: "Discover the identity through an OIDC issuer and verify tokens with its keys.",
    },
    issuer: {
      label: "Issuer",
      description: "The issuer URL from the provider's discovery document.",
    },
    jwksUrl: {
      label: "JWKS URL",
      description: "Optional. Leave empty to use the issuer's discovery document.",
    },
  },
  passkey: {
    enabled: {
      label: "Enable passkey sign-in",
      description: "Let visitors sign in with a passkey instead of a password.",
    },
    rpName: {
      label: "RP name",
      description: "Shown in the passkey prompt.",
    },
    rpId: {
      label: "RP ID",
      description: "The deployed domain, such as example.com.",
    },
    autofill: "Use this site",
    autofillHint: "Fills the current host and {{origin}}; values you already entered are kept.",
    rpOrigins: {
      label: "Expected origins",
      description: "Comma separated. Each must match the site that creates the passkey.",
      hint: "For example https://example.com, https://www.example.com",
      placeholder: "Add an origin",
      warning:
        "Changing the RP ID or origins invalidates every existing passkey. Users must register again.",
    },
  },
  secret: {
    stored: "Stored — leave blank to keep.",
    clear: "Clear stored secret",
    keep: "Keep stored secret",
    cleared: "The stored secret will be cleared when you save.",
  },
  errors: {
    required: "This field is required.",
    url: "Use an absolute http:// or https:// URL.",
    secretRequired: "Enter a client secret.",
    rpOrigins: "Each origin must be an absolute http:// or https:// URL.",
    saveFailed: "The instance rejected these settings. Check the highlighted fields.",
  },
};

export type AdminAuthenticationMessages = DeepStringify<typeof en>;

const zh: AdminAuthenticationMessages = {
  title: "身份认证",
  tabs: {
    oauth2: "第三方登录",
    passkey: "Passkey",
  },
  oauth2: {
    enabled: {
      label: "启用第三方登录",
      description: "允许访客通过 OAuth 2.0 / OpenID Connect 身份提供商登录。",
    },
    autoProvision: {
      label: "首次登录自动创建账号",
      description: "访客第一次通过该提供商登录时自动创建成员账号。仍需开启注册，并受账号上限约束。",
    },
    provider: {
      label: "提供商",
      description:
        "选择 GitHub 或 Google 会自动填入下方端点；其他服务请选择「其他」，再填写标识，例如 authentik、keycloak。",
      other: "其他",
      customPlaceholder: "authentik、keycloak",
      customHint: "回调地址中的提供商标识：{{url}}",
    },
    clientId: {
      label: "客户端 ID",
      description: "由提供商为该应用签发。",
    },
    clientSecret: {
      label: "客户端密钥",
      description: "由提供商签发。加密保存，之后不再显示。",
    },
    authUrl: {
      label: "授权地址",
      description: "提供商让用户确认登录的地址。",
    },
    tokenUrl: {
      label: "令牌地址",
      description: "用授权码换取令牌的接口。",
    },
    userinfoUrl: {
      label: "用户信息地址",
      description: "返回已登录用户资料的接口。",
    },
    redirectUrl: {
      label: "回调地址",
      description: "请向提供商登记这个完整地址，会随提供商 ID 与当前域名自动生成。",
      copy: "复制回调地址",
      copied: "已复制",
      copyFailed: "复制失败",
    },
    scopes: {
      label: "授权范围",
      description: "添加提供方要求的授权范围，例如 openid、email。",
      placeholder: "添加授权范围",
    },
    isOidc: {
      label: "OpenID Connect",
      description: "通过 OIDC 签发者发现身份，并用其密钥验证令牌。",
    },
    issuer: {
      label: "签发者",
      description: "提供商发现文档中的签发者地址。",
    },
    jwksUrl: {
      label: "JWKS 地址",
      description: "可选。留空时使用签发者的发现文档。",
    },
  },
  passkey: {
    enabled: {
      label: "启用 Passkey 登录",
      description: "允许访客使用 Passkey 免密登录，无需输入密码。",
    },
    rpName: {
      label: "RP 名称",
      description: "显示在 Passkey 提示中。",
    },
    rpId: {
      label: "RP ID",
      description: "依赖的部署域名，例如 example.com。",
    },
    autofill: "使用当前站点",
    autofillHint: "填入当前域名与 {{origin}}，已填写的值不会被覆盖。",
    rpOrigins: {
      label: "预期来源",
      description: "以逗号分隔。每一项都必须与创建 Passkey 的站点一致。",
      hint: "例如 https://example.com, https://www.example.com",
      placeholder: "添加来源",
      warning: "修改 RP ID 或来源会使所有已注册的 Passkey 失效，用户需要重新注册。",
    },
  },
  secret: {
    stored: "已保存——留空即可保留。",
    clear: "清除已保存的密钥",
    keep: "保留已保存的密钥",
    cleared: "保存后将清除已保存的密钥。",
  },
  errors: {
    required: "此项为必填项。",
    url: "请使用完整的 http:// 或 https:// 地址。",
    secretRequired: "请输入客户端密钥。",
    rpOrigins: "每个来源都必须是完整的 http:// 或 https:// 地址。",
    saveFailed: "实例拒绝了这些设置。请检查标出的字段。",
  },
};

export const adminAuthentication = { en, zh };
