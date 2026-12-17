import type { Comment } from "@ech0/api-client";

/**
 * Stable seed for a comment's generated avatar. The id keeps the image stable
 * for one comment while name and source separate guests from members.
 */
export function commentAvatarSeed(
  comment: Pick<Comment, "id" | "authorName" | "source">,
): string {
  return `${comment.id ?? ""}-${comment.authorName?.trim() ?? ""}-${comment.source ?? ""}`;
}
