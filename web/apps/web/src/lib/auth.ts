import type { Session } from "@ech0/api-client";

/** Owner and admin share every instance-level control. */
export function isAdministrator(session: Session | null | undefined): boolean {
  return session?.user.role === "owner" || session?.user.role === "admin";
}

/** The display handle for the signed-in account, or an empty string. */
export function accountLabel(session: Session | null | undefined): string {
  return session?.user.username ?? "";
}
