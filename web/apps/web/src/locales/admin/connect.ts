import type { DeepStringify } from "../type";

const en = {
  tabs: {
    identity: "Instance identity",
    peers: "Connected instances",
  },
  profile: {
    protocol: "Protocol version",
    protocolHint: "The Ech0 Connect protocol version this instance speaks.",
    instanceId: "Instance ID",
    instanceIdHint: "The unique identifier for this instance.",
    url: "Canonical URL",
    urlHint: "The standard public address other instances reach this one at.",
    name: "Instance name",
    nameHint: "The name this instance publishes.",
    locale: "Default language",
    localeHint: "The default language this instance publishes.",
    missing: "Not set",
    copy: "Copy {{label}}",
    copied: "Copied.",
    copyFailed: "Could not copy. Select the value and copy it manually.",
  },
  add: {
    title: "Add an instance",
    description:
      "Enter the public address of another Ech0 instance. HTTP and HTTPS are supported; a trailing slash is ignored and the instance's public profile is read automatically.",
    label: "Instance URL",
    placeholder: "https://",
    submit: "Add instance",
    submitting: "Adding…",
    invalid: "Enter an absolute http:// or https:// URL.",
    success: "Instance added.",
  },
  peers: {
    title: "Instance list",
    description: "Manage the other Ech0 instances this one is connected to.",
    emptyTitle: "No other instances connected yet.",
  },
  peer: {
    instanceIdLabel: "Instance ID",
    unnamed: "Unnamed instance",
    status: {
      ok: "Reachable",
      stale: "Needs refresh",
      error: "Unreachable",
      identity_changed: "Identity changed",
      unknown: "Unknown",
    },
    statusHelp: {
      ok: "The last check matched the stored identity.",
      stale: "The stored profile is old. Check again to refresh it.",
      error: "The last check failed.",
      identity_changed:
        "This instance's identity no longer matches what was stored. Only remove and re-add it if you trust the new one.",
      unknown: "This instance has not been checked yet.",
    },
    lastProbe: "Last checked {{time}}",
    neverProbed: "Never checked",
    probe: "Check again",
    probing: "Checking…",
    probeSuccess: "Instance checked.",
    probeProblem: "The check finished, but the instance did not answer correctly.",
    remove: "Remove",
    removeTitle: "Remove this instance?",
    removeDescription: "{{name}} will disappear from Connect. The remote instance is not affected.",
    removeConfirm: "Remove instance",
    removing: "Removing…",
    removeSuccess: "Instance removed.",
  },
};

export type AdminConnectMessages = DeepStringify<typeof en>;

const zh: AdminConnectMessages = {
  tabs: {
    identity: "实例信息",
    peers: "已连接实例",
  },
  profile: {
    protocol: "协议版本",
    protocolHint: "当前使用的 Ech0 Connect 协议版本。",
    instanceId: "实例 ID",
    instanceIdHint: "当前实例的唯一标识。",
    url: "规范地址",
    urlHint: "当前实例对外公开的标准访问地址。",
    name: "实例名称",
    nameHint: "当前实例公开显示的名称。",
    locale: "默认语言",
    localeHint: "当前实例公开的默认语言。",
    missing: "未设置",
    copy: "复制{{label}}",
    copied: "已复制。",
    copyFailed: "复制失败，请手动选中并复制。",
  },
  add: {
    title: "添加实例",
    description:
      "输入其他 Ech0 实例的公开访问地址，支持 HTTP 和 HTTPS。系统会自动忽略末尾的斜杠，并读取实例公开信息。",
    label: "实例地址",
    placeholder: "https://",
    submit: "添加实例",
    submitting: "添加中…",
    invalid: "请填写完整的 http:// 或 https:// 地址。",
    success: "实例已添加。",
  },
  peers: {
    title: "实例列表",
    description: "管理与当前实例建立连接的其他 Ech0 实例。",
    emptyTitle: "还没有连接其他实例。",
  },
  peer: {
    instanceIdLabel: "实例 ID",
    unnamed: "未命名实例",
    status: {
      ok: "连接正常",
      stale: "需要刷新",
      error: "无法连接",
      identity_changed: "身份已变更",
      unknown: "未知",
    },
    statusHelp: {
      ok: "上次检查与已保存的身份一致。",
      stale: "保存的资料已经过时，重新检查即可刷新。",
      error: "上次检查失败。",
      identity_changed: "该实例的身份与保存时不再一致。只有在信任新实例时才应删除并重新添加。",
      unknown: "尚未检查过这个实例。",
    },
    lastProbe: "上次检查于 {{time}}",
    neverProbed: "从未检查",
    probe: "重新检查",
    probing: "检查中…",
    probeSuccess: "实例检查完成。",
    probeProblem: "检查已完成，但实例没有正确响应。",
    remove: "移除",
    removeTitle: "移除这个实例？",
    removeDescription: "{{name}} 将从 Ech0 Connect 中移除，不会影响远程实例本身。",
    removeConfirm: "移除实例",
    removing: "移除中…",
    removeSuccess: "实例已移除。",
  },
};

export const adminConnect = { en, zh };
