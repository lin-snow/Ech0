export type ApiErrorKind = "api" | "network" | "aborted" | "timeout" | "decode" | "unsupported";

export interface FieldViolation {
  field: string;
  description: string;
}

export interface ApiErrorInit {
  kind: ApiErrorKind;
  status?: number;
  code?: number;
  reason?: string;
  field?: string;
  violations?: FieldViolation[];
  requestId?: string;
  retryAfter?: number;
  cause?: unknown;
}

export class ApiError extends Error {
  readonly kind: ApiErrorKind;
  readonly status: number;
  readonly code: number;
  readonly reason: string;
  readonly field: string;
  readonly violations: FieldViolation[];
  readonly requestId: string;
  readonly retryAfter: number | undefined;

  constructor(message: string, init: ApiErrorInit) {
    super(message, { cause: init.cause });
    this.name = "ApiError";
    this.kind = init.kind;
    this.status = init.status ?? 0;
    this.code = init.code ?? 0;
    this.reason = init.reason ?? "";
    this.field = init.field ?? "";
    this.violations = init.violations ?? [];
    this.requestId = init.requestId ?? "";
    this.retryAfter = init.retryAfter;
  }
}

export function isApiError(value: unknown): value is ApiError {
  return value instanceof ApiError;
}

export function isUnauthorized(value: unknown): value is ApiError {
  return isApiError(value) && (value.status === 401 || value.code === 16);
}

function record(value: unknown): Record<string, unknown> {
  return typeof value === "object" && value !== null ? (value as Record<string, unknown>) : {};
}

function text(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function violationsOf(detail: Record<string, unknown>): FieldViolation[] {
  if (!Array.isArray(detail.fieldViolations)) return [];
  return detail.fieldViolations.flatMap((item) => {
    const violation = record(item);
    const field = text(violation.field);
    return field ? [{ field, description: text(violation.description) }] : [];
  });
}

export function apiErrorFromResponse(status: number, payload: unknown, headers: Headers): ApiError {
  const body = record(payload);
  const details = Array.isArray(body.details) ? body.details : [];
  let reason = "";
  let field = "";
  let violations: FieldViolation[] = [];

  for (const item of details) {
    const detail = record(item);
    if (!reason) reason = text(detail.reason);
    const metadata = record(detail.metadata);
    if (!field) field = text(metadata.field);
    if (violations.length === 0) violations = violationsOf(detail);
  }

  const retryAfter = Number(headers.get("Retry-After"));
  const message = text(body.message) || `HTTP ${status}`;

  return new ApiError(message, {
    kind: "api",
    status,
    code: typeof body.code === "number" && Number.isFinite(body.code) ? body.code : 13,
    reason,
    field,
    violations,
    requestId:
      text(headers.get("X-Request-Id")) ||
      text(headers.get("Grpc-Metadata-X-Request-Id")) ||
      text(record(record(body.error)).requestId),
    retryAfter: Number.isFinite(retryAfter) ? retryAfter : undefined,
  });
}
