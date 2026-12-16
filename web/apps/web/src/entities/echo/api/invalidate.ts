import type { QueryClient } from "@tanstack/react-query";
import { echoKeys } from "./keys";

/**
 * Every cache entry derived from the Echo set: streams, tag counts, and the
 * heatmap all read it; a detail entry only matters when the id is known.
 */
export function invalidateEcho(queryClient: QueryClient, id?: string): void {
  void queryClient.invalidateQueries({ queryKey: echoKeys.lists() });
  void queryClient.invalidateQueries({ queryKey: echoKeys.tags() });
  void queryClient.invalidateQueries({ queryKey: echoKeys.activity() });
  if (id) void queryClient.invalidateQueries({ queryKey: echoKeys.detail(id) });
}
