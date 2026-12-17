import type { Session } from "@ech0/api-client";
import { describe, expect, it } from "vite-plus/test";
import { accountLabel, isAdministrator } from "./auth";

function session(role: string, username?: string): Session {
  return {
    kind: "session",
    credentialId: "credential",
    scopes: [],
    audience: "web",
    createdAt: "2026-01-01T00:00:00Z",
    expiresAt: "2026-02-01T00:00:00Z",
    user: { id: "user", role, username },
  } as unknown as Session;
}

describe("isAdministrator", () => {
  it("accepts owner and admin, rejects members and no session", () => {
    expect(isAdministrator(session("owner"))).toBe(true);
    expect(isAdministrator(session("admin"))).toBe(true);
    expect(isAdministrator(session("member"))).toBe(false);
    expect(isAdministrator(null)).toBe(false);
    expect(isAdministrator(undefined)).toBe(false);
  });
});

describe("accountLabel", () => {
  it("uses the username and tolerates an anonymous visitor", () => {
    expect(accountLabel(session("member", "ada"))).toBe("ada");
    expect(accountLabel(null)).toBe("");
  });
});
