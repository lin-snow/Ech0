import { Dialog, DialogContent, DialogTitle } from "@ech0/ui/dialog";
import { useTranslation } from "react-i18next";
import { useImageLightbox } from "@/entities/echo";
import { Avatar } from "@/shared/ui/Avatar";
import { MarkdownContent } from "@/shared/ui/MarkdownContent";
import { resolveArticleContent, type ArticleState } from "../model";

export interface PreviewAuthor {
  name: string;
  username: string;
  avatarUrl?: string;
}

interface ArticlePreviewDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  state: ArticleState;
  author: PreviewAuthor;
}

export function ArticlePreviewDialog({
  open,
  onOpenChange,
  state,
  author,
}: ArticlePreviewDialogProps) {
  const { t } = useTranslation();
  const openImage = useImageLightbox();
  const cover = state.attachments.find((attachment) => attachment.isCover);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[86dvh] max-w-[44rem] overflow-y-auto">
        <DialogTitle className="sr-only">{t("articles.studio.preview")}</DialogTitle>

        <article className="flex flex-col gap-md">
          {cover ? (
            <button
              type="button"
              aria-haspopup="dialog"
              aria-label={t("echoCard.openImage")}
              onClick={() => openImage([{ src: cover.url, alt: state.title.trim() }], 0)}
              className="block w-full cursor-zoom-in focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
            >
              <img
                src={cover.url}
                alt=""
                className="aspect-[5/2] w-full border border-line object-cover"
              />
            </button>
          ) : null}

          <h1 className="text-2xl font-bold leading-tight tracking-tight text-ink">
            {state.title.trim() || t("articles.studio.titlePlaceholder")}
          </h1>

          <div className="flex items-center gap-sm">
            <Avatar
              src={author.avatarUrl}
              name={author.name}
              fallback={author.name.slice(0, 1).toUpperCase()}
              className="size-8"
            />
            <div className="min-w-0">
              <div className="truncate text-sm font-medium text-ink">{author.name}</div>
              <div className="truncate text-xs text-muted">@{author.username}</div>
            </div>
          </div>

          {state.tags.length > 0 ? (
            <div className="flex flex-wrap gap-xs">
              {state.tags.map((tag) => (
                <span
                  key={tag.id}
                  className="border border-line px-xs py-[2px] text-xs text-muted"
                >
                  #{tag.label}
                </span>
              ))}
            </div>
          ) : null}

          {state.content.trim() ? (
            <MarkdownContent
              source={resolveArticleContent(state.content)}
              profile="article"
              collapse={false}
              onImageClick={openImage}
            />
          ) : (
            <p className="text-sm text-muted">{t("articles.studio.contentPlaceholder")}</p>
          )}
        </article>
      </DialogContent>
    </Dialog>
  );
}
