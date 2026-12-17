import type { DeepStringify } from "../type";

const en = {
  title: "Advanced",
  tabs: {
    egress: "Outbound proxy",
    snapshot: "Automatic backups",
    captcha: "Human verification",
  },
  egress: {
    mode: {
      label: "Proxy mode",
      description: "How Ech0 proxies its outbound HTTP requests.",
      inherit: "Follow environment",
      direct: "No proxy",
      proxy: "Custom proxy",
    },
    url: {
      label: "Proxy URL",
      description: "Supports http, https, socks5, and socks5h.",
      placeholder: "socks5://127.0.0.1:1080",
    },
    username: {
      label: "Username",
      description: "Optional. Required when the proxy uses a password.",
    },
    password: {
      label: "Password",
      description: "Stored encrypted. Leave blank to keep the current password.",
      storedPlaceholder: "Stored — leave blank to keep",
      clear: "Clear stored password",
      keep: "Keep stored password",
      clearHint: "Saving now removes the stored password.",
    },
    noProxy: {
      label: "Proxy bypass",
      description: "Hosts and IPs that skip the proxy, separated by commas.",
      placeholder: "localhost, 127.0.0.1, ::1",
    },
    bypassPrivate: {
      label: "Bypass private addresses",
      description: "Never send private network addresses through the proxy.",
    },
  },
  snapshot: {
    enabled: {
      label: "Scheduled backups",
      description:
        "Create backups automatically on the schedule below. Files go to the backups directory under the data directory and the three newest are kept.",
    },
    cron: {
      label: "Backup schedule",
      description: "Set how often backups run; custom plans use a five-field cron expression.",
      placeholder: "0 3 * * *",
      hint: "Minute hour day month weekday. For example, 0 3 * * * runs daily at 03:00.",
    },
    schedule: {
      title: "Backup schedule",
      description: "Choose a preset, or enter a cron expression when you need one.",
      edit: "Edit schedule",
      time: "Time",
      weekday: "Day of week",
      day: "Day of month",
      cron: "Cron expression",
      cronHint: "Five fields: minute hour day month weekday.",
      mode: {
        label: "Frequency",
        daily: "Daily",
        weekly: "Weekly",
        monthly: "Monthly",
        custom: "Custom",
      },
      summary: {
        empty: "Not scheduled",
        daily: "Every day at {{time}}",
        weekly: "Every {{weekday}} at {{time}}",
        monthly: "Day {{day}} of every month at {{time}}",
        custom: "Custom: {{cron}}",
      },
    },
  },
  captcha: {
    enabled: {
      label: "Human verification",
      description: "Ask visitors to solve a proof-of-work challenge before protected actions.",
    },
    protectLogin: {
      label: "Login verification",
      description: "Require a challenge before sign-in.",
    },
    protectRegister: {
      label: "Registration verification",
      description: "Require a challenge before creating an account.",
    },
    protectComment: {
      label: "Comment verification",
      description: "Require a challenge before posting a comment.",
    },
    difficulty: {
      label: "Verification difficulty",
      description: "How much work the browser must do; higher is harder. Choose 2–6.",
    },
    errors: {
      number: "Enter a number.",
      difficulty: "Use a whole number between 2 and 6.",
    },
  },
  errors: {
    urlRequired: "Enter the proxy URL.",
    urlInvalid: "Use an http, https, socks5, or socks5h URL without credentials.",
    usernameRequired: "Enter a username for the proxy password.",
    cronRequired: "Enter a cron schedule.",
    cronFields: "Use a five-field cron expression.",
  },
  saveFailed: "The instance rejected these settings. Check the highlighted fields.",
};

export type AdminAdvancedMessages = DeepStringify<typeof en>;

const zh: AdminAdvancedMessages = {
  title: "高级",
  tabs: {
    egress: "出站代理",
    snapshot: "自动备份",
    captcha: "人机验证",
  },
  egress: {
    mode: {
      label: "代理模式",
      description: "设置出站 HTTP 请求的代理方式。",
      inherit: "跟随环境变量",
      direct: "不使用代理",
      proxy: "使用自定义代理",
    },
    url: {
      label: "代理地址",
      description: "支持 http、https、socks5 和 socks5h。",
      placeholder: "socks5://127.0.0.1:1080",
    },
    username: {
      label: "用户名",
      description: "可选。代理需要密码时必须填写。",
    },
    password: {
      label: "密码",
      description: "加密保存。留空表示保留当前密码。",
      storedPlaceholder: "已保存，留空即可保留",
      clear: "清除已保存的密码",
      keep: "保留已保存的密码",
      clearHint: "保存后将删除已保存的密码。",
    },
    noProxy: {
      label: "代理绕过地址",
      description: "设置无需经过代理的主机名或 IP 地址，多个地址使用逗号分隔。",
      placeholder: "localhost, 127.0.0.1, ::1",
    },
    bypassPrivate: {
      label: "跳过私有地址",
      description: "私有网络地址不经过代理。",
    },
  },
  snapshot: {
    enabled: {
      label: "启用定时备份",
      description:
        "按照设定的计划自动创建备份，文件保存在数据目录下的 backups 目录，最多保留 3 份。",
    },
    cron: {
      label: "备份计划",
      description: "设置备份执行频率，支持预设计划和自定义 Cron 表达式。",
      placeholder: "0 3 * * *",
      hint: "依次为分、时、日、月、星期。例如 0 3 * * * 表示每天 03:00 执行。",
    },
    schedule: {
      title: "备份计划",
      description: "选择预设计划，需要时也可以直接填写 Cron 表达式。",
      edit: "编辑计划",
      time: "时间",
      weekday: "星期",
      day: "每月日期",
      cron: "cron 表达式",
      cronHint: "共五段：分、时、日、月、星期。",
      mode: {
        label: "频率",
        daily: "每天",
        weekly: "每周",
        monthly: "每月",
        custom: "自定义",
      },
      summary: {
        empty: "未安排",
        daily: "每天 {{time}}",
        weekly: "每周{{weekday}} {{time}}",
        monthly: "每月 {{day}} 日 {{time}}",
        custom: "自定义：{{cron}}",
      },
    },
  },
  captcha: {
    enabled: {
      label: "启用人机验证",
      description: "开启后，访客需要完成计算验证才能执行受保护的操作。",
    },
    protectLogin: {
      label: "登录验证",
      description: "登录前要求完成验证。",
    },
    protectRegister: {
      label: "注册验证",
      description: "注册账号前要求完成验证。",
    },
    protectComment: {
      label: "评论验证",
      description: "提交评论前要求完成验证。",
    },
    difficulty: {
      label: "验证难度",
      description: "设置验证所需的计算量，数值越高，浏览器需要完成的计算工作越多。可选 2–6。",
    },
    errors: {
      number: "请输入数字。",
      difficulty: "请输入 2 到 6 之间的整数。",
    },
  },
  errors: {
    urlRequired: "请填写代理地址。",
    urlInvalid: "请使用 http、https、socks5 或 socks5h 地址，且不要包含账号信息。",
    usernameRequired: "设置了代理密码时，请填写用户名。",
    cronRequired: "请填写 cron 执行计划。",
    cronFields: "请使用五段式 cron 表达式。",
  },
  saveFailed: "实例拒绝了这些设置，请检查高亮的字段。",
};

export const adminAdvanced = { en, zh };
