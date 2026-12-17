import { ApiError } from "@/api/errors";
import { describe, expect, it } from "vite-plus/test";
import {
  createLoginSchema,
  createRegisterSchema,
  loginFailureOf,
  providerInitial,
  providerLabel,
  registerFailureOf,
} from "./model";

const t = (key: string) => key;

describe("createLoginSchema", () => {
  const schema = createLoginSchema(t);

  it("requires a username and a password", () => {
    expect(schema.safeParse({ username: "  ", password: "" }).success).toBe(false);
  });

  it("trims the username but keeps the password verbatim", () => {
    const result = schema.safeParse({ username: "  ada ", password: " secret " });
    expect(result.success).toBe(true);
    if (result.success) {
      expect(result.data).toEqual({ username: "ada", password: " secret " });
    }
  });
});

describe("createRegisterSchema", () => {
  const schema = createRegisterSchema(t);

  it("accepts an empty optional email", () => {
    const result = schema.safeParse({ username: "ada", email: "", password: "password123" });
    expect(result.success).toBe(true);
  });

  it("rejects a username outside the allowed alphabet", () => {
    const result = schema.safeParse({
      username: "ada lovelace",
      email: "",
      password: "password123",
    });
    expect(result.success).toBe(false);
  });

  it("rejects an email with a scheme", () => {
    const result = schema.safeParse({
      username: "ada",
      email: "mailto:ada@example.com",
      password: "password123",
    });
    expect(result.success).toBe(false);
  });

  it("enforces the password length", () => {
    expect(schema.safeParse({ username: "ada", email: "", password: "short" }).success).toBe(false);
  });
});

describe("loginFailureOf", () => {
  it("maps 401 to invalid credentials", () => {
    expect(loginFailureOf(new ApiError("x", { kind: "api", status: 401 }))).toEqual({
      kind: "invalid",
    });
  });

  it("maps 403 to a disabled account", () => {
    expect(loginFailureOf(new ApiError("x", { kind: "api", status: 403 }))).toEqual({
      kind: "disabled",
    });
  });

  it("floors the retry delay at one second", () => {
    const error = new ApiError("x", { kind: "api", status: 429, retryAfter: 0 });
    expect(loginFailureOf(error)).toEqual({ kind: "rateLimited", retryAfter: 1 });
  });

  it("falls back to generic for transport errors", () => {
    expect(loginFailureOf(new Error("offline"))).toEqual({ kind: "generic" });
  });
});

describe("registerFailureOf", () => {
  it("separates the quota from a closed registration", () => {
    expect(
      registerFailureOf(new ApiError("x", { kind: "api", status: 403, reason: "QUOTA_EXCEEDED" })),
    ).toEqual({ kind: "quota" });
    expect(registerFailureOf(new ApiError("x", { kind: "api", status: 403 }))).toEqual({
      kind: "closed",
    });
  });

  it("maps a conflict", () => {
    expect(registerFailureOf(new ApiError("x", { kind: "api", status: 409 }))).toEqual({
      kind: "conflict",
    });
  });
});

describe("provider labels", () => {
  it("uses the known label and otherwise the configured name", () => {
    expect(providerLabel({ id: "github", name: "github" })).toBe("GitHub");
    expect(providerLabel({ id: "gitlab", name: "GitLab" })).toBe("GitLab");
  });

  it("uses the first letter for the badge", () => {
    expect(providerInitial({ id: "qq", name: "qq" })).toBe("Q");
  });
});
