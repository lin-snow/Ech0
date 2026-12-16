import { queryOptions } from "@tanstack/react-query";
import type { Echo } from "@ech0/api-client";
import { api } from "@/api/client";
import { echoKeys } from "@/entities/echo";

/** Editor caches carry the wire Echo so the next write can send its version. */
export function articleEditorKey(id: string) {
  return [...echoKeys.all, "article-editor", id] as const;
}

export function articleEditorQuery(id: string) {
  return queryOptions({
    queryKey: articleEditorKey(id),
    queryFn: (): Promise<Echo> => api.echoes.get(id),
    staleTime: Infinity,
    gcTime: 5 * 60_000,
  });
}
