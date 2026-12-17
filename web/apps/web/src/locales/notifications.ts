import type { DeepStringify } from "./type";

const en = {
  title: "Notifications",
  description: "Replies, likes and system messages land here.",
  unreadCount: "{{total}} unread",
  allRead: "All caught up",
  filters: {
    all: "All",
    unread: "Unread",
  },
  actions: {
    markRead: "Mark as read",
    markAllRead: "Mark all as read",
    retry: "Try again",
    newArrivals: "{{total}} new",
    viewAll: "View all notifications",
  },
  empty: {
    all: "Nothing to read yet.",
    unread: "You are all caught up.",
  },
  kinds: {
    commentCreated: {
      byAuthor: "{{author}} commented on your echo",
      anonymous: "Someone commented on your echo",
    },
    commentModerated: {
      approved: "Your comment was approved",
      rejected: "Your comment was rejected",
      updated: "Your comment was updated",
    },
    echoLiked: {
      byActor: "{{actor}} liked your echo",
      anonymous: "Someone liked your echo",
    },
    unknown: "You have a new notification",
  },
  preferences: {
    title: "Email notifications",
    description: "Manage each kind of email notification. Turning one off stops those emails.",
    categories: {
      comment: "Comments",
      like: "Likes",
      account: "Account",
      security: "Security",
      system: "System",
    },
    states: {
      policy: "Following the instance policy",
      overridden: "Set for this account",
      instanceOff: "Not enabled on this instance",
      locked: "Always sent, cannot be turned off",
    },
    reset: "Use default",
    footnote: "Security and account-change notices ignore personal settings.",
  },
};

const zh: DeepStringify<typeof en> = {
  title: "通知",
  description: "评论回复、点赞和系统消息会出现在这里。",
  unreadCount: "{{total}} 条未读",
  allRead: "已全部读完",
  filters: {
    all: "全部",
    unread: "未读",
  },
  actions: {
    markRead: "标为已读",
    markAllRead: "全部标为已读",
    retry: "重试",
    newArrivals: "{{total}} 条新通知",
    viewAll: "查看全部通知",
  },
  empty: {
    all: "暂时没有通知。",
    unread: "没有未读通知。",
  },
  kinds: {
    commentCreated: {
      byAuthor: "{{author}} 评论了你的发布",
      anonymous: "有人评论了你的发布",
    },
    commentModerated: {
      approved: "你的评论已通过审核",
      rejected: "你的评论未通过审核",
      updated: "你的评论状态已更新",
    },
    echoLiked: {
      byActor: "{{actor}} 赞了你的发布",
      anonymous: "有人赞了你的发布",
    },
    unknown: "你有一条新通知",
  },
  preferences: {
    title: "邮件通知",
    description: "管理各类邮件通知。关闭后将不再接收对应邮件。",
    categories: {
      comment: "评论",
      like: "点赞",
      account: "账号",
      security: "安全",
      system: "系统",
    },
    states: {
      policy: "跟随实例设置",
      overridden: "已单独设置",
      instanceOff: "实例未启用",
      locked: "始终发送，不可关闭",
    },
    reset: "恢复默认",
    footnote: "安全通知和账号变更通知不受个人设置影响。",
  },
};

export const notificationsMessages = { en, zh };
