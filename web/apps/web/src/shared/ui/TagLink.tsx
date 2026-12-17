import { cn } from "@ech0/ui/cn";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";

/** The minimum shape every tag surface needs to address a tag page. */
export interface TagRef {
  id: string;
  label: string;
}

interface TagLinkProps {
  tag: TagRef;
  variant?: "inline" | "chip";
  count?: number;
  /**
   * A sentence reads in prose ("51 echoes"); a bare count is the numeral alone,
   * which is all a narrow rail chip has room for.
   */
  countStyle?: "sentence" | "bare";
  className?: string;
}

/**
 * One tag, one destination. Inline tags read as part of an Echo's meta row;
 * chip tags are the browsable form used by the tag index.
 */
export function TagLink({
  tag,
  variant = "inline",
  count,
  countStyle = "sentence",
  className,
}: TagLinkProps) {
  const { t, i18n } = useTranslation();

  return (
    <Link
      to="/tags/$tagId"
      params={{ tagId: tag.id }}
      className={cn("tag-link", className)}
      data-variant={variant}
    >
      <span className="tag-link__label">
        <span className="tag-link__hash" aria-hidden="true">#</span>{tag.label}
      </span>
      {count === undefined ? null : (
        <span className="tag-link__count">
          {countStyle === "bare" ? count.toLocaleString(i18n.language) : t("tags.count", { count })}
        </span>
      )}
    </Link>
  );
}

interface TagLinksProps {
  tags: readonly TagRef[];
  className?: string;
  label?: string;
}

/** An accessible list for surfaces that render several tags in a row. */
export function TagLinks({ tags, className, label }: TagLinksProps) {
  const { t } = useTranslation();

  if (tags.length === 0) return null;

  return (
    <ul className={cn("tag-links", className)} aria-label={label ?? t("tags.title")}>
      {tags.map((tag) => (
        <li key={tag.id}>
          <TagLink tag={tag} />
        </li>
      ))}
    </ul>
  );
}
