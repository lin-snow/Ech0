import { QueryClient } from "@tanstack/react-query";

/**
 * The single server-state cache.
 *
 * Reads retry once, mutations never retry, no refetch on window focus, and the
 * cache is never persisted to storage — private data must not survive an
 * identity change.
 */
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      gcTime: 5 * 60_000,
      retry: 1,
      refetchOnWindowFocus: false,
      refetchOnReconnect: true,
    },
    mutations: {
      retry: 0,
    },
  },
});

/** Drop every cached server response. Called on logout, 401, and account switch. */
export function clearServerState(): void {
  queryClient.clear();
}
