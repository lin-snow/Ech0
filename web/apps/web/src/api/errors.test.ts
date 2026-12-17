import { ApiError } from "@ech0/api-client";
import { describe, expect, it } from "vite-plus/test";
import {
  errorCategoryOf,
  errorMessageKey,
  errorRequestId,
  fieldErrorsOf,
  isSessionStale,
} from "./errors";

describe("errorCategoryOf", () => {
  it("maps transport failures to network", () => {
    expect(errorCategoryOf(new ApiError("offline", { kind: "network" }))).toBe("network");
    expect(errorCategoryOf(new ApiError("timeout", { kind: "timeout" }))).toBe("network");
  });

  it("uses HTTP status when the transport is api", () => {
    expect(errorCategoryOf(new ApiError("401", { kind: "api", status: 401 }))).toBe("auth");
    expect(errorCategoryOf(new ApiError("404", { kind: "api", status: 404 }))).toBe("not-found");
    expect(errorCategoryOf(new ApiError("429", { kind: "api", status: 429 }))).toBe("rate-limit");
    expect(errorCategoryOf(new ApiError("400", { kind: "api", status: 400 }))).toBe("validation");
    expect(errorCategoryOf(new ApiError("503", { kind: "api", status: 503 }))).toBe("server");
  });

  it("falls back to gRPC codes and unknown errors", () => {
    expect(errorCategoryOf(new ApiError("denied", { kind: "api", code: 7 }))).toBe("auth");
    expect(errorCategoryOf(new ApiError("missing", { kind: "api", code: 5 }))).toBe("not-found");
    expect(errorCategoryOf(new ApiError("boom", { kind: "api", code: 13 }))).toBe("server");
    expect(errorCategoryOf(new Error("plain"))).toBe("unknown");
  });
});

describe("error helpers", () => {
  const error = new ApiError("stale", {
    kind: "api",
    status: 401,
    reason: "SESSION_STALE",
    requestId: "req-1",
    violations: [{ field: "email", description: "already taken" }],
  });

  it("resolves the translated message key", () => {
    expect(errorMessageKey(error)).toBe("error.kinds.auth");
  });

  it("exposes the request id and field violations", () => {
    expect(errorRequestId(error)).toBe("req-1");
    expect(fieldErrorsOf(error)).toEqual([{ field: "email", message: "already taken" }]);
  });

  it("recognizes a stale session", () => {
    expect(isSessionStale(error)).toBe(true);
    expect(isSessionStale(new Error("other"))).toBe(false);
  });
});
