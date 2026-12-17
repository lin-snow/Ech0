import type { Session } from "@ech0/api-client";

/** Refresh a little before the server boundary so a request cannot cross it mid-flight. */
export const FRESH_MARGIN_MS = 30_000;

/** Whether a session can pass an `authz.MaxAuthAge` check right now. */
export function isSessionFresh(session: Session | null | undefined): boolean {
  if (!session) return false;
  const freshUntil = Date.parse(session.freshUntil);
  return Number.isFinite(freshUntil) && freshUntil - FRESH_MARGIN_MS > Date.now();
}
