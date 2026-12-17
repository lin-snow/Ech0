import { cn } from "@ech0/ui/cn";
import { useTranslation } from "react-i18next";
import { MarkdownContent } from "@/shared/ui/MarkdownContent";
import type { EchoView } from "../model/types";
import { EchoDetailLink } from "./EchoDetailLink";
import { EchoExtension } from "./EchoExtension";
import { EchoMedia } from "./EchoMedia";
import { useImageLightbox } from "./useImageLightbox";

export interface EchoCardBodyProps {
  echo: EchoView;
  /** Clip a long body to the reading limit with an expand control. */
  clamp?: boolean;
  /** Above-the-fold rows load their media eagerly; the rest stay lazy. */
  priority?: boolean;
  /** `feed` uses the timeline's tight line rhythm; `reading` opens it up. */
  density?: "feed" | "reading";
  /** Surfaces with their own visibility badge turn the private note off. */
  showPrivateNote?: boolean;
  /**
   * Link an article title to its reading page. Turn off for remote Echoes:
   * the row's source link is the only way off the instance.
   */
  linkTitle?: boolean;
  className?: string;
}

/**
 * One Echo's body, in body order: prose, then the extension card, then media.
 *
 * Every surface renders this, so a timeline row, a peer card, and the reading
 * page cannot drift apart.
 */
export function EchoCardBody({
  echo,
  clamp = false,
  priority = false,
  density = "reading",
  showPrivateNote = true,
  linkTitle = true,
  className,
}: EchoCardBodyProps) {
  const { t } = useTranslation();
  const openImage = useImageLightbox();
  const profile = echo.kind === "article" ? "article" : "echo";
  const hasProse = echo.blocks.some((block) => block.kind === "markdown");

  return (
    <div className={cn("flex flex-col", density === "feed" ? "gap-xs" : "gap-md", className)}>
      {echo.kind === "article" && echo.coverUrl ? (
        <button
          type="button"
          aria-haspopup="dialog"
          aria-label={t("echoCard.openImage")}
          onClick={() => openImage([{ src: echo.coverUrl, alt: echo.title }], 0)}
          className="block w-full cursor-zoom-in outline-none"
        >
          <img
            src={echo.coverUrl}
            alt={echo.title || ""}
            loading={priority ? "eager" : "lazy"}
            className="aspect-[5/2] w-full border border-line object-cover"
          />
        </button>
      ) : null}

      {echo.kind === "article" && echo.title ? (
        linkTitle ? (
          <EchoDetailLink
            echo={echo}
            className="text-title font-semibold tracking-title text-ink hover:underline"
          >
            {echo.title}
          </EchoDetailLink>
        ) : (
          <span className="text-title font-semibold tracking-title text-ink">{echo.title}</span>
        )
      ) : null}

      {echo.blocks.map((block, index) =>
        block.kind === "markdown" ? (
          <MarkdownContent
            key={`text-${index}`}
            source={block.source}
            className={density === "feed" ? "prose--feed" : undefined}
            profile={profile}
            collapse={clamp}
            onImageClick={openImage}
          />
        ) : null,
      )}

      {echo.extension ? (
        <div className={cn(hasProse && "mt-sm")}>
          <EchoExtension extension={echo.extension} />
        </div>
      ) : null}

      {echo.blocks.map((block, index) =>
        block.kind === "attachments" ? (
          <EchoMedia
            key={`media-${index}`}
            plan={block.plan}
            priority={priority}
            className={cn(hasProse && "mt-sm")}
          />
        ) : null,
      )}

      {showPrivateNote && echo.isPrivate ? (
        <p className="text-micro text-muted">{t("echoCard.private")}</p>
      ) : null}
    </div>
  );
}
