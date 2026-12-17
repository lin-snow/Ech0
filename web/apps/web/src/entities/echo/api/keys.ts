export interface EchoListFilters {
  search?: string;
  tagIds?: string[];
  visibility?: "all" | "public" | "protected" | "private";
  mine?: boolean;
  authorUsername?: string;
  kind?: "echo" | "article";
  status?: "draft" | "published";
}

/** The server matches login handles case-insensitively after trimming. */
export function normalizeAuthorUsername(value: string | undefined): string {
  return value?.trim().toLowerCase() ?? "";
}

/**
 * Normalize filters before they become a query key, so two callers that mean
 * the same stream share one cache entry regardless of undefined/empty shapes.
 */
function filterKey(filters: EchoListFilters) {
  return {
    search: filters.search?.trim() ?? "",
    tagIds: filters.tagIds?.length ? [...filters.tagIds].sort() : [],
    visibility: filters.visibility ?? "all",
    mine: filters.mine ?? false,
    authorUsername: normalizeAuthorUsername(filters.authorUsername),
    kind: filters.kind ?? "",
    status: filters.status ?? "",
  };
}

export const echoKeys = {
  all: ["echoes"] as const,
  lists: () => [...echoKeys.all, "list"] as const,
  list: (filters: EchoListFilters) => [...echoKeys.lists(), filterKey(filters)] as const,
  details: () => [...echoKeys.all, "detail"] as const,
  detail: (id: string) => [...echoKeys.details(), id] as const,
  editors: () => [...echoKeys.all, "editor"] as const,
  editor: (id: string) => [...echoKeys.editors(), id] as const,
  likes: (id: string) => [...echoKeys.all, "likes", id] as const,
  reactionCatalog: () => [...echoKeys.all, "reaction-catalog"] as const,
  tags: () => [...echoKeys.all, "tags"] as const,
  activity: () => [...echoKeys.all, "activity"] as const,
};
