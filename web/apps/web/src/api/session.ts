import type { Session } from "@ech0/api-client";
import { queryOptions, useQuery, type QueryClient } from "@tanstack/react-query";
import { api } from "./client";
import { sessionKeys } from "./keys";

/**
 * The current credential and its user.
 *
 * `api.auth.session()` answers 401 with `null`, so a signed-out visitor is a
 * valid result rather than an error; only transport failures throw.
 */
export const sessionQuery = queryOptions({
  queryKey: sessionKeys.all,
  queryFn: (): Promise<Session | null> => api.auth.session(),
  staleTime: 60_000,
});

export function useSession() {
  return useQuery(sessionQuery);
}

/**
 * Write a session into the cache the moment the backend mints it. The cookie
 * is already set, so refetching would only add a round trip before navigation.
 */
export function adoptSession(queryClient: QueryClient, session: Session): void {
  queryClient.setQueryData(sessionQuery.queryKey, session);
}
