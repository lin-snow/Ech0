import type { DeepStringify } from "../type";

const en = {
  title: "Members",
  empty: "No members yet.",
  loadMore: "Load more members",
  noEmail: "No email",
  created: "Joined {{date}}",
  you: "You",
  roles: {
    owner: "Owner",
    admin: "Administrator",
    member: "Member",
  },
  statuses: {
    disabled: "Disabled",
  },
  actions: {
    more: "Actions for {{name}}",
    makeAdmin: "Make administrator",
    makeMember: "Make member",
    disable: "Disable",
    enable: "Enable",
    transfer: "Transfer ownership",
    purge: "Delete permanently",
  },
  disable: {
    title: "Disable this account?",
    description:
      "{{name}} will be signed out and cannot sign in again until the account is enabled.",
    pending: "Disabling…",
  },
  transfer: {
    title: "Transfer ownership?",
    description:
      "{{name}} becomes the owner of this instance. You will become an administrator and lose owner-only controls. You cannot undo this yourself.",
    confirm: "Transfer ownership",
    pending: "Transferring…",
  },
  purge: {
    title: "Delete this account permanently?",
    description: "{{name}} and their personal data will be removed. This cannot be undone.",
    confirmLabel: "Type {{username}} to confirm",
    confirmHint: "The username must match exactly.",
    confirm: "Delete permanently",
    pending: "Deleting…",
  },
  toasts: {
    roleUpdated: "Role updated for {{name}}.",
    statusUpdated: "Status updated for {{name}}.",
    transferred: "Ownership transferred to {{name}}.",
    purged: "{{name}} was permanently deleted.",
  },
};

export type AdminUsersMessages = DeepStringify<typeof en>;

const zh: AdminUsersMessages = {
  title: "成员",
  empty: "还没有成员。",
  loadMore: "加载更多成员",
  noEmail: "未填写邮箱",
  created: "加入于 {{date}}",
  you: "你",
  roles: {
    owner: "所有者",
    admin: "管理员",
    member: "成员",
  },
  statuses: {
    disabled: "已停用",
  },
  actions: {
    more: "{{name}} 的操作",
    makeAdmin: "设为管理员",
    makeMember: "转为成员",
    disable: "停用",
    enable: "启用",
    transfer: "转移所有权",
    purge: "永久删除",
  },
  disable: {
    title: "停用此账号？",
    description: "{{name}} 将被登出，并且在重新启用前无法再次登录。",
    pending: "正在停用…",
  },
  transfer: {
    title: "转移所有权？",
    description:
      "{{name}} 将成为本实例的所有者。你将变为管理员，并失去仅限所有者的控制权限。此操作无法由你自己撤销。",
    confirm: "转移所有权",
    pending: "正在转移…",
  },
  purge: {
    title: "永久删除此账号？",
    description: "{{name}} 及其个人数据将被移除，且无法恢复。",
    confirmLabel: "输入 {{username}} 以确认",
    confirmHint: "用户名必须完全一致。",
    confirm: "永久删除",
    pending: "正在删除…",
  },
  toasts: {
    roleUpdated: "已更新 {{name}} 的角色。",
    statusUpdated: "已更新 {{name}} 的状态。",
    transferred: "已将所有权转移给 {{name}}。",
    purged: "{{name}} 已被永久删除。",
  },
};

export const adminUsers = { en, zh };
