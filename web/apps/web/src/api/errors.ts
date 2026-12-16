import { isApiError } from "@ech0/api-client";

// One import seam for the rest of the app: features never reach into the
// transport package for the error guard or the error class.
export { ApiError, isApiError } from "@ech0/api-client";

/** The categories the UI branches on. Never branch on a server message. */
export type ErrorCategory =
  | "network"
  | "auth"
  | "validation"
  | "not-found"
  | "rate-limit"
  | "server"
  | "unknown";

const ERROR_KEYS = {
  network: "error.kinds.network",
  auth: "error.kinds.auth",
  validation: "error.kinds.validation",
  "not-found": "error.kinds.notFound",
  "rate-limit": "error.kinds.rateLimit",
  server: "error.kinds.server",
  unknown: "error.kinds.unknown",
} as const satisfies Record<ErrorCategory, string>;

/**
 * Map the transport error onto one category. gRPC codes are checked alongside
 * HTTP status because the gateway preserves both.
 */
export function errorCategoryOf(error: unknown): ErrorCategory {
  if (!isApiError(error)) return "unknown";
  if (error.kind === "network" || error.kind === "timeout" || error.kind === "aborted") {
    return "network";
  }
  if (error.kind === "decode") return "server";

  if (error.status === 401 || error.status === 403) return "auth";
  if (error.code === 16 || error.code === 7) return "auth";
  if (error.status === 404 || error.code === 5) return "not-found";
  if (error.status === 429 || error.code === 8) return "rate-limit";
  if (error.status === 400 || error.code === 3) return "validation";
  if (error.status >= 500 || error.code === 13 || error.code === 14) return "server";
  return "unknown";
}

/** The i18n key for a category; the message itself lives in the locale files. */
export function errorMessageKey(error: unknown): (typeof ERROR_KEYS)[ErrorCategory] {
  return ERROR_KEYS[errorCategoryOf(error)];
}

export function errorRequestId(error: unknown): string {
  return isApiError(error) ? error.requestId : "";
}

/** Field violations are already shaped for form `setError` calls. */
export function fieldErrorsOf(error: unknown): { field: string; message: string }[] {
  if (!isApiError(error)) return [];
  return error.violations.map(({ field, description }) => ({ field, message: description }));
}

/** A stale session is a step-up prompt, not an ordinary failure. */
export function isSessionStale(error: unknown): boolean {
  return isApiError(error) && error.reason === "SESSION_STALE";
}

/** The single logging seam. Callers add context; the sink can be swapped. */
export function reportError(error: unknown, context: string): void {
  console.error(`[${context}]`, error);
}
