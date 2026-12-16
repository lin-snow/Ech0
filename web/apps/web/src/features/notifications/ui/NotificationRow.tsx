import type { Notification } from "@ech0/api-client";
import type { TFunction } from "i18next";
import { cn } from "@ech0/ui/cn";
import { Link } from "@tanstack/react-router";
import { Check } from "lucide-react";
import { useTranslation } from "react-i18next";
import { formatRelativeTime } from "@/lib/date";
import { useAcknowledgeNotification } from "../api";
import {
  isUnread,
  notificationEchoId,
  notificationExcerpt,
  notificationHeadline,
  notificationKind,
  type NotificationHeadline,
  type NotificationKind,
} from "../model";

function headlineText(t: TFunction, headline: NotificationHeadline): string {
  switch (headline.key) {
    case "notifications.kinds.commentCreated.byAuthor":
      return t(headline.key, headline.values);
    case "notifications.kinds.echoLiked.byActor":
      return t(headline.key, headline.values);
    default:
      return t(headline.key);
  }
}

const EMOJI: Record<NotificationKind, string> = {
  "comment.created": "💬",
  "comment.moderated": "🛡️",
  "echo.liked": "❤️",
  unknown: "🔔",
};

/**
 * One inbox row. Opening it marks it read and follows the Echo; the trailing
 * check marks it read without leaving the panel.
 */
export function NotificationRow({ item }: { item: Notification }) {
  const { t, i18n } = useTranslation();
  const acknowledge = useAcknowledgeNotification();

  const kind = notificationKind(item.kind);
  const headline = notificationHeadline(item);
  const excerpt = notificationExcerpt(item);
  const echoId = notificationEchoId(item);
  const unread = isUnread(item);
  const emoji = EMOJI[kind];

  const body = (
    <>
      <span
        className="flex size-8 shrink-0 items-center justify-center text-xl leading-none"
        aria-hidden="true"
      >
        {emoji}
      </span>
      <span className="min-w-0 flex-1">
        <span className="flex items-baseline gap-sm">
          <span
            className={cn(
              "min-w-0 flex-1 text-sm leading-snug",
              unread ? "font-semibold text-ink" : "font-medium text-ink-2",
            )}
          >
            {headlineText(t, headline)}
          </span>
          <time dateTime={item.createTime} className="shrink-0 text-xs text-muted">
            {formatRelativeTime(item.createTime, i18n.language)}
          </time>
        </span>
        {excerpt ? (
          <span className="mt-2xs line-clamp-2 break-words text-[0.8125rem] leading-relaxed text-muted">
            {excerpt}
          </span>
        ) : null}
      </span>
    </>
  );

  return (
    <li className="notif-row" data-unread={unread || undefined}>
      {unread ? <span className="notif-dot" aria-hidden="true" /> : null}

      {echoId ? (
        <Link
          to="/echo/$echoId"
          params={{ echoId }}
          className="notif-row__link"
          onClick={() => {
            if (unread) acknowledge.mutate(item.id);
          }}
        >
          {body}
        </Link>
      ) : (
        <div className="notif-row__link">{body}</div>
      )}

      {unread ? (
        <button
          type="button"
          className="notif-mark"
          aria-label={t("notifications.actions.markRead")}
          title={t("notifications.actions.markRead")}
          onClick={() => acknowledge.mutate(item.id)}
        >
          <Check size={14} strokeWidth={2} aria-hidden="true" />
        </button>
      ) : null}
    </li>
  );
}
