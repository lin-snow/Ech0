import type { Comment } from "@ech0/api-client";
import { Button } from "@ech0/ui/button";
import { cn } from "@ech0/ui/cn";
import { Menu, MenuContent, MenuItem, MenuTrigger } from "@ech0/ui/menu";
import { MessageCircle, MoreHorizontal, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { commentAvatarSeed } from "@/entities/comment";
import { generatedAvatarSrc } from "@/lib/avatar";
import { formatDateTime, formatRelativeTime } from "@/lib/date";
import { Avatar } from "@/shared/ui/Avatar";

export interface CommentItemProps {
  comment: Comment;
  nested?: boolean;
  replyToName?: string;
  isAdmin: boolean;
  onReply: (comment: Comment) => void;
  onDelete?: (comment: Comment) => void;
}

/** One public comment row: author, body, reply action, and admin delete. */
export function CommentItem({
  comment,
  nested = false,
  replyToName,
  isAdmin,
  onReply,
  onDelete,
}: CommentItemProps) {
  const { t, i18n } = useTranslation();
  const authorName = comment.authorName?.trim() || t("comments.anonymous");

  if (comment.deleted === true) {
    return <p className="py-xs text-compact italic text-muted">{t("comments.deleted")}</p>;
  }

  const timestamp = comment.createTime || "";
  const createdAt = timestamp ? formatDateTime(timestamp, i18n.language) : undefined;
  const relativeTime = timestamp ? formatRelativeTime(timestamp, i18n.language) : "";
  const avatarSize = nested ? 32 : 36;

  return (
    <div className="flex items-start gap-md">
      <Avatar
        name={authorName}
        src={generatedAvatarSrc(commentAvatarSeed(comment), avatarSize)}
        className={cn("shrink-0", nested ? "size-8" : "size-9")}
      />
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 items-center gap-sm">
          {comment.authorWebsite ? (
            <a
              href={comment.authorWebsite}
              target="_blank"
              rel="nofollow ugc noopener noreferrer"
              className="truncate text-compact font-medium text-ink hover:underline"
            >
              {authorName}
            </a>
          ) : (
            <span className="truncate text-compact font-medium text-ink">{authorName}</span>
          )}
          {timestamp ? (
            <time
              dateTime={timestamp}
              title={createdAt}
              className="shrink-0 text-meta text-muted"
            >
              {relativeTime}
            </time>
          ) : null}
          {isAdmin && onDelete ? (
            <Menu>
              <MenuTrigger
                render={
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="ml-auto h-[30px] w-9 p-0 text-muted"
                    aria-label={t("comments.actions.more")}
                  />
                }
              >
                <MoreHorizontal size={16} aria-hidden="true" />
              </MenuTrigger>
              <MenuContent>
                <MenuItem tone="danger" onClick={() => onDelete(comment)}>
                  <Trash2 size={14} aria-hidden="true" />
                  {t("comments.actions.delete")}
                </MenuItem>
              </MenuContent>
            </Menu>
          ) : null}
        </div>

        {replyToName ? (
          <p className="mt-2xs text-meta text-muted">
            {t("comments.replyingTo", { name: replyToName })}
          </p>
        ) : null}

        <p className="mt-2xs whitespace-pre-wrap break-words text-compact leading-relaxed text-ink [overflow-wrap:anywhere]">
          {comment.content}
        </p>

        <div className="mt-xs flex items-center">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-7 gap-xs px-xs text-muted hover:text-ink"
            aria-label={t("comments.replyTo", { name: authorName })}
            onClick={() => onReply(comment)}
          >
            <MessageCircle size={13} aria-hidden="true" />
            {t("comments.reply")}
          </Button>
        </div>
      </div>
    </div>
  );
}
