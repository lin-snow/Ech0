import type { DeepStringify } from "../type";

const en = {
  title: "Email & notifications",
  tabs: {
    mail: "Mail service",
    policy: "Notification settings",
  },
  groups: {
    channels: "Channels",
    triggers: "Triggers",
  },
  fields: {
    enabled: {
      label: "Enable mail service",
      description: "Send email through this SMTP server.",
    },
    host: {
      label: "SMTP host",
      description: "Hostname of the relay that accepts the mail.",
    },
    port: {
      label: "SMTP port",
      description: "587 for STARTTLS, 465 for implicit TLS. Port 465 always uses implicit TLS.",
    },
    tls: {
      label: "Encryption",
      description:
        "Encryption cannot be turned off. Port 465 uses implicit TLS; on other ports SSL/TLS requires STARTTLS and fails without it, while STARTTLS upgrades only when the server offers it.",
      mandatory: "SSL/TLS",
      opportunistic: "STARTTLS",
    },
    username: {
      label: "SMTP username",
      description: "Optional when the server does not require authentication.",
    },
    password: {
      label: "SMTP password",
      description: "Stored encrypted and never shown again.",
    },
    fromName: {
      label: "From name",
      description: "Optional display name shown beside the address.",
    },
    from: {
      label: "From address",
      description: "Sender mailbox your recipients see.",
    },
    timeoutSeconds: {
      label: "Timeout",
      description: "Seconds to wait for the SMTP server.",
    },
    inAppEnabled: {
      label: "Enable in-app notifications",
      description: "Write items to each member's notification inbox.",
    },
    emailEnabled: {
      label: "Enable email notifications",
      description: "Deliver notifications by email through the mail service.",
    },
    emailComment: {
      label: "Comment notification email",
      description: "Email admins when someone leaves a comment.",
    },
  },
  dependencies: {
    mailDisabled: "Enable the mail service on the Mail service tab first.",
    emailComment: "Comment notification email requires email notifications.",
    testDisabled: "Enable and save the mail service before sending a test email.",
  },
  secret: {
    stored: "Stored — leave blank to keep.",
    clear: "Clear stored password",
    keep: "Keep stored password",
    cleared: "The stored password will be cleared when you save.",
  },
  actions: {
    test: "Send test email",
    testDescription: "Sends one email to your account address using the saved settings.",
    testing: "Sending…",
  },
  toasts: {
    testSent: "Test email sent.",
  },
  errors: {
    required: "This field is required.",
    host: "An SMTP host is required when the mail service is enabled.",
    from: "A from address is required when the mail service is enabled.",
    fromInvalid: "Enter a valid email address.",
    number: "Enter a number.",
    port: "Use a port between 1 and 65535.",
    timeout: "Use a whole number between 1 and 300 seconds.",
    saveFailed: "The instance rejected these settings. Check the highlighted fields.",
    testPrecondition:
      "The mail service is not ready. Enable and save it, and make sure your account has an email address.",
  },
};

export type AdminNotificationsMessages = DeepStringify<typeof en>;

const zh: AdminNotificationsMessages = {
  title: "邮件与通知",
  tabs: {
    mail: "邮件服务",
    policy: "通知设置",
  },
  groups: {
    channels: "渠道",
    triggers: "触发规则",
  },
  fields: {
    enabled: {
      label: "启用邮件服务",
      description: "通过此 SMTP 服务器发送邮件。",
    },
    host: {
      label: "SMTP 服务器地址",
      description: "接受邮件的 SMTP 服务器主机名。",
    },
    port: {
      label: "SMTP 端口",
      description: "STARTTLS 常用 587，隐式 TLS 常用 465；端口为 465 时固定使用隐式 TLS。",
    },
    tls: {
      label: "加密方式",
      description:
        "无法关闭加密：端口 465 使用隐式 SSL/TLS；其他端口下，SSL/TLS 要求服务器支持 STARTTLS，否则发送失败；STARTTLS 仅在服务器提供时升级。",
      mandatory: "SSL/TLS",
      opportunistic: "STARTTLS",
    },
    username: {
      label: "SMTP 用户名",
      description: "服务器不要求认证时可留空。",
    },
    password: {
      label: "SMTP 密码",
      description: "加密保存，之后不再显示。",
    },
    fromName: {
      label: "发件人名称",
      description: "可选，显示在邮箱地址旁。",
    },
    from: {
      label: "发件人邮箱",
      description: "收件人看到的发件地址。",
    },
    timeoutSeconds: {
      label: "超时时间",
      description: "等待 SMTP 服务器的秒数。",
    },
    inAppEnabled: {
      label: "启用站内通知",
      description: "将通知写入每位成员的通知收件箱。",
    },
    emailEnabled: {
      label: "启用邮件通知",
      description: "通过邮件服务投递通知。",
    },
    emailComment: {
      label: "评论邮件通知",
      description: "有人发表评论时通过邮件提醒管理员。",
    },
  },
  dependencies: {
    mailDisabled: "在“邮件服务”标签页启用邮件服务后，邮件通知才可用。",
    emailComment: "评论邮件通知需要先启用邮件通知。",
    testDisabled: "先启用并保存邮件服务，再发送测试邮件。",
  },
  secret: {
    stored: "已保存——留空即可保留。",
    clear: "清除已保存的密码",
    keep: "保留已保存的密码",
    cleared: "保存后将清除已保存的密码。",
  },
  actions: {
    test: "发送测试邮件",
    testDescription: "使用已保存的配置，向你的账户邮箱发送一封测试邮件。",
    testing: "发送中…",
  },
  toasts: {
    testSent: "测试邮件已发送。",
  },
  errors: {
    required: "此项为必填项。",
    host: "启用邮件服务时必须填写 SMTP 服务器地址。",
    from: "启用邮件服务时必须填写发件人邮箱。",
    fromInvalid: "请输入有效的电子邮件地址。",
    number: "请输入数字。",
    port: "请使用 1 到 65535 之间的端口。",
    timeout: "请输入 1 到 300 之间的整数秒。",
    saveFailed: "实例拒绝了这些设置。请检查标出的字段。",
    testPrecondition: "邮件服务尚未就绪。请先启用并保存，并确保账户已填写邮箱地址。",
  },
};

export const adminNotifications = { en, zh };
