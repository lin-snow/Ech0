import type { DeepStringify } from "../type";

const en = {
  title: "Comments",
  tabs: {
    settings: "Comment settings",
    list: "Comment list",
  },
  filters: {
    status: "Status",
    statusAll: "All statuses",
    statusPending: "Pending",
    statusApproved: "Approved",
    statusRejected: "Rejected",
    search: "Search",
    searchPlaceholder: "Name, email or content",
    searchAction: "Search",
  },
  statuses: {
    pending: "Pending",
    approved: "Approved",
    rejected: "Rejected",
  },
  list: {
    title: "Comment moderation",
    description: "Review, moderate, and manage every comment.",
    loading: "Loading comments…",
    loadingMore: "Loading…",
    loadMore: "Load more",
    loaded: "{{count}} loaded",
    retry: "Retry",
    empty: "No comments yet.",
    noMatches: "No comments match these filters.",
    anonymous: "Anonymous",
    pinned: "Pinned",
    echo: "Echo #{{id}}",
    echoEmpty: "No text",
    showMore: "Show full comment",
    showLess: "Show less",
    selectAll: "Select all visible comments",
    selectRow: "Select the comment by {{name}}",
    selected: "{{count}} selected",
    columns: {
      name: "Name",
      email: "Email",
      content: "Comment",
      status: "Status",
      pinned: "Pinned",
      actions: "Actions",
    },
    batch: {
      approve: "Approve selected",
      reject: "Reject selected",
      delete: "Delete selected",
      deleteTitle: "Delete {{count}} selected comments?",
      deleteBody:
        "This permanently removes the selected comments. Replies may remain as tombstones.",
    },
  },
  actions: {
    approve: "Approve",
    reject: "Reject",
    pin: "Pin",
    unpin: "Unpin",
    delete: "Delete",
    deleteTitle: "Delete this comment?",
    deleteBody:
      "This permanently removes the comment from “{{name}}”. Replies may remain as tombstones.",
    deleteConfirm: "Delete",
  },
  toast: {
    approved: "Comment approved.",
    rejected: "Comment rejected.",
    pinned: "Comment pinned.",
    unpinned: "Comment unpinned.",
    deleted: "Comment deleted.",
  },
  policy: {
    title: "Comment rules",
    enabled: {
      label: "Enable comments",
      description: "Controls whether visitors can post comments on the site.",
    },
    requireApproval: {
      label: "Comment approval",
      description: "When on, new comments stay hidden until a moderator approves them.",
    },
  },
};

export type AdminCommentsMessages = DeepStringify<typeof en>;

const zh: AdminCommentsMessages = {
  title: "评论",
  tabs: {
    settings: "评论设置",
    list: "评论列表",
  },
  filters: {
    status: "状态",
    statusAll: "全部状态",
    statusPending: "待审核",
    statusApproved: "已通过",
    statusRejected: "已拒绝",
    search: "搜索",
    searchPlaceholder: "昵称、邮箱或内容",
    searchAction: "搜索",
  },
  statuses: {
    pending: "待审核",
    approved: "已通过",
    rejected: "已拒绝",
  },
  list: {
    title: "评论管理",
    description: "查看、审核和管理所有评论。",
    loading: "正在加载评论…",
    loadingMore: "加载中…",
    loadMore: "加载更多",
    loaded: "已加载 {{count}} 条",
    retry: "重试",
    empty: "还没有评论。",
    noMatches: "没有符合当前筛选条件的评论。",
    anonymous: "匿名",
    pinned: "已置顶",
    echo: "Echo #{{id}}",
    echoEmpty: "无文字内容",
    showMore: "查看完整评论",
    showLess: "收起",
    selectAll: "全选当前评论",
    selectRow: "选择 {{name}} 的评论",
    selected: "已选 {{count}} 条",
    columns: {
      name: "昵称",
      email: "邮箱",
      content: "评论内容",
      status: "状态",
      pinned: "置顶",
      actions: "操作",
    },
    batch: {
      approve: "批量通过",
      reject: "批量拒绝",
      delete: "批量删除",
      deleteTitle: "删除选中的 {{count}} 条评论？",
      deleteBody: "将永久删除选中的评论，其回复可能以墓碑形式保留。",
    },
  },
  actions: {
    approve: "通过",
    reject: "拒绝",
    pin: "置顶",
    unpin: "取消置顶",
    delete: "删除",
    deleteTitle: "删除这条评论？",
    deleteBody: "将永久删除“{{name}}”的评论，其回复可能以墓碑形式保留。",
    deleteConfirm: "删除",
  },
  toast: {
    approved: "评论已通过。",
    rejected: "评论已拒绝。",
    pinned: "评论已置顶。",
    unpinned: "已取消置顶。",
    deleted: "评论已删除。",
  },
  policy: {
    title: "评论规则",
    enabled: {
      label: "启用评论",
      description: "控制站点是否允许访客发表评论。",
    },
    requireApproval: {
      label: "评论审核",
      description: "开启后，访客提交的评论需要经过审核才能公开显示。",
    },
  },
};

export const adminComments = { en, zh };
