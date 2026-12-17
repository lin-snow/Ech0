import type { ApiClient } from "@ech0/api-client";
import type { QueryClient } from "@tanstack/react-query";

/** What every route, guard, and loader receives from the router. */
export interface RouterContext {
  queryClient: QueryClient;
  api: ApiClient;
}
