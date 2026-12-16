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
  className,
}: EchoCardBodyProps) {
  const { t } = useTranslation();
  const openImage = useImageLightbox();
  const profile = echo.kind === "article" ? "article" : "echo";

  return (
    <div className={cn("flex flex-col", density === "feed" ? "gap-xs" : "gap-md", className)}>
      {echo.kind === "article" && echo.coverUrl ? (
        <button
          type="button"
          aria-haspopup="dialog"
          aria-label={t("echoCard.openImage")}
          onClick={() => openImage([{ src: echo.coverUrl, alt: echo.title }], 0)}
          className="block w-full cursor-zoom-in focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ink"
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
        <EchoDetailLink
          echo={echo}
          className="text-title font-semibold tracking-title text-ink hover:underline"
        >
          {echo.title}
        </EchoDetailLink>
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

      {echo.extension ? <EchoExtension extension={echo.extension} /> : null}

      {echo.blocks.map((block, index) =>
        block.kind === "attachments" ? (
          <EchoMedia key={`media-${index}`} plan={block.plan} priority={priority} />
        ) : null,
      )}

      {echo.isPrivate ? (
        <p className="text-micro text-muted">{t("echoCard.private")}</p>
      ) : null}
    </div>
  );
}
