import type { QueryClient } from "@tanstack/react-query";
import { redirect } from "@tanstack/react-router";
import { instanceQuery, publicSettingsQuery } from "@/api/queries";
import { sessionQuery } from "@/api/session";
import type { Session } from "@ech0/api-client";
import { isAdministrator } from "@/lib/auth";
import { safeRedirect } from "@/lib/url";

export interface GuardContext {
  queryClient: QueryClient;
}

/**
 * One bootstrap for every navigation: the instance decides whether setup is
 * still open, then the session and public settings warm the cache. `staleTime:
 * 'static'` reuses cached data without a blocking refetch; Query remains the
 * freshness authority.
 */
export async function bootstrap(context: GuardContext, pathname: string): Promise<void> {
  const instance = await context.queryClient.query({
    ...instanceQuery,
    staleTime: "static",
  });

  if (!instance.initialized) {
    if (pathname !== "/setup") throw redirect({ to: "/setup" });
    return;
  }

  await Promise.all([
    context.queryClient.query({ ...publicSettingsQuery, staleTime: "static" }),
    context.queryClient.query({ ...sessionQuery, staleTime: "static" }),
  ]);

  if (pathname === "/setup") throw redirect({ to: "/" });
}

/**
 * Resolve the signed-in identity or bounce to sign-in, preserving the full
 * target (path, params, search) so flows such as `/device?code=…` survive.
 */
export async function requireSession(context: GuardContext, redirectTo: string): Promise<Session> {
  const session = await context.queryClient.query({
    ...sessionQuery,
    staleTime: "static",
  });

  if (!session) {
    throw redirect({ to: "/login", search: { redirect: redirectTo } });
  }
  return session;
}

/** Session plus the admin gate; members fall back to the timeline. */
export async function requireAdministrator(
  context: GuardContext,
  redirectTo: string,
): Promise<Session> {
  const session = await requireSession(context, redirectTo);
  if (!isAdministrator(session)) {
    throw redirect({ to: "/" });
  }
  return session;
}

/** Signed-in visitors skip the credential screens. */
export async function requireAnonymous(
  context: GuardContext,
  target: string | undefined,
): Promise<void> {
  const session = await context.queryClient.query({
    ...sessionQuery,
    staleTime: "static",
  });

  if (session) {
    throw redirect({ href: safeRedirect(target) });
  }
}
