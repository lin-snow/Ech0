import { useMatchRoute } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";

/** What leads the centre bar instead of the instance brand. */
export type CenterBarLead =
  | { kind: "back"; to: "/" | "/articles"; label: string }
  | { kind: "tags" }
  | { kind: "tag"; tagId: string }
  | { kind: "search" }
  | { kind: "explore" }
  | { kind: "about" }
  | { kind: "privacy" };

/**
 * Detail routes put a back link in the centre bar's leading slot; the search
 * route puts the search title there. Other routes keep their default mark.
 */
export function useCenterBarLead(): CenterBarLead | null {
  const { t } = useTranslation();
  const matchRoute = useMatchRoute();

  if (matchRoute({ to: "/echo/$echoId", fuzzy: false })) {
    return { kind: "back", to: "/", label: t("nav.back") };
  }
  if (matchRoute({ to: "/articles/$articleId", fuzzy: false })) {
    return { kind: "back", to: "/articles", label: t("articles.back") };
  }
  const tag = matchRoute({ to: "/tags/$tagId", fuzzy: false });
  if (tag) {
    return { kind: "tag", tagId: tag.tagId };
  }
  if (matchRoute({ to: "/tags", fuzzy: false })) {
    return { kind: "tags" };
  }
  if (matchRoute({ to: "/search", fuzzy: false })) {
    return { kind: "search" };
  }
  if (matchRoute({ to: "/explore", fuzzy: false })) {
    return { kind: "explore" };
  }
  if (matchRoute({ to: "/about", fuzzy: false })) {
    return { kind: "about" };
  }
  if (matchRoute({ to: "/privacy", fuzzy: false })) {
    return { kind: "privacy" };
  }
  return null;
}
