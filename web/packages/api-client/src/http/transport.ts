import { ApiError, apiErrorFromResponse } from "./errors";
import type {
  ApiTransport,
  HeaderSource,
  HttpTransportOptions,
  RequestSpec,
  UploadSpec,
  UnauthorizedHandler,
} from "./types";
import { trimLeadingSlashes, trimTrailingSlashes } from "./url";

function joinURL(baseURL: string, path: string): string {
  if (!baseURL) return path;
  return `${trimTrailingSlashes(baseURL)}/${trimLeadingSlashes(path)}`;
}

function appendQuery(url: string, query: RequestSpec["query"]): string {
  if (!query) return url;
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null) continue;
    if (Array.isArray(value)) {
      for (const item of value) params.append(key, String(item));
    } else {
      params.set(key, String(value));
    }
  }
  const encoded = params.toString();
  return encoded ? `${url}?${encoded}` : url;
}

async function headersOf(source: HeaderSource | undefined): Promise<Headers> {
  return new Headers(typeof source === "function" ? await source() : source);
}

function timeoutSignal(timeoutMs: number | undefined) {
  if (!timeoutMs || timeoutMs <= 0) return { signal: undefined, cancel: () => {} };
  if (typeof AbortSignal.timeout === "function") {
    return { signal: AbortSignal.timeout(timeoutMs), cancel: () => {} };
  }
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(new Error("timeout")), timeoutMs);
  return { signal: controller.signal, cancel: () => clearTimeout(timer) };
}

function combinedSignal(signal: AbortSignal | null | undefined, timeout: AbortSignal | undefined) {
  if (signal && timeout) return AbortSignal.any([signal, timeout]);
  return signal ?? timeout;
}

function abortedError(error: unknown, timedOut: boolean): ApiError {
  if (timedOut) {
    return new ApiError("request timed out", { kind: "timeout", cause: error });
  }
  return new ApiError("request aborted", { kind: "aborted", cause: error });
}

function networkError(error: unknown): ApiError {
  return new ApiError(error instanceof Error ? error.message : "network error", {
    kind: "network",
    cause: error,
  });
}

export function createHttpTransport(options: HttpTransportOptions = {}): ApiTransport {
  const baseURL = options.baseURL ?? "";
  const fetchImpl = options.fetch ?? globalThis.fetch;
  let unauthorizedHandler = options.onUnauthorized;

  async function authHeaders(
    source: HeaderSource | undefined,
  ): Promise<{ headers: Headers; token: string | null }> {
    const headers = await headersOf(source);
    const token = options.getToken ? await options.getToken() : null;
    if (token && !headers.has("Authorization")) headers.set("Authorization", `Bearer ${token}`);
    return { headers, token };
  }

  function rejectUnauthorized(
    spec: { skipUnauthorizedHandler?: boolean },
    failure: ApiError,
  ): ApiError {
    if (!spec.skipUnauthorizedHandler && (failure.status === 401 || failure.code === 16)) {
      unauthorizedHandler?.();
    }
    return failure;
  }

  async function request<T>(spec: RequestSpec): Promise<T> {
    const { headers, token } = await authHeaders(spec.headers ?? options.headers);

    let body: BodyInit | undefined = spec.bodyInit;
    if (body === undefined && spec.body !== undefined) {
      body = JSON.stringify(spec.body);
      if (!headers.has("Content-Type")) headers.set("Content-Type", "application/json");
    }
    if (!headers.has("Accept")) headers.set("Accept", "application/json");

    const timeout = timeoutSignal(spec.timeoutMs ?? options.timeoutMs);
    const signal = combinedSignal(spec.signal, timeout.signal);

    let response: Response;
    try {
      response = await fetchImpl(appendQuery(joinURL(baseURL, spec.path), spec.query), {
        method: spec.method.toUpperCase(),
        headers,
        body,
        signal,
        credentials: spec.credentials ?? options.credentials ?? (token ? "omit" : "include"),
      });
    } catch (error) {
      timeout.cancel();
      if (signal?.aborted) throw abortedError(error, timeout.signal?.aborted === true);
      throw networkError(error);
    }
    timeout.cancel();

    const raw = await response.text();
    let payload: unknown;
    if (raw) {
      try {
        payload = JSON.parse(raw);
      } catch (error) {
        if (response.ok) {
          throw new ApiError("response is not valid JSON", { kind: "decode", cause: error });
        }
      }
    }

    if (!response.ok) {
      throw rejectUnauthorized(
        spec,
        apiErrorFromResponse(response.status, payload, response.headers),
      );
    }

    return (raw ? payload : undefined) as T;
  }

  function upload<T>(spec: UploadSpec): Promise<T> {
    if (typeof XMLHttpRequest === "undefined") {
      return Promise.reject(
        new ApiError("upload requires XMLHttpRequest", { kind: "unsupported" }),
      );
    }

    const { promise, resolve, reject } = Promise.withResolvers<T>();
    const xhr = new XMLHttpRequest();
    const abort = () => xhr.abort();
    const cleanup = () => spec.signal?.removeEventListener("abort", abort);

    void (async () => {
      const { headers } = await authHeaders(spec.headers ?? options.headers);

      xhr.open("POST", joinURL(baseURL, spec.path));
      const timeoutMs = spec.timeoutMs ?? options.timeoutMs;
      if (timeoutMs && timeoutMs > 0) xhr.timeout = timeoutMs;
      xhr.withCredentials = (spec.credentials ?? options.credentials ?? "include") === "include";
      headers.forEach((value, key) => xhr.setRequestHeader(key, value));

      xhr.upload.onprogress = (event) => {
        if (event.lengthComputable && event.total > 0) {
          spec.onProgress?.(Math.round((event.loaded / event.total) * 100));
        }
      };
      xhr.ontimeout = () => {
        cleanup();
        reject(new ApiError("request timed out", { kind: "timeout" }));
      };
      xhr.onerror = () => {
        cleanup();
        reject(new ApiError("network error", { kind: "network" }));
      };
      xhr.onabort = () => {
        cleanup();
        reject(new ApiError("upload aborted", { kind: "aborted" }));
      };
      xhr.onload = () => {
        cleanup();
        let payload: unknown;
        try {
          payload = xhr.responseText ? JSON.parse(xhr.responseText) : undefined;
        } catch {
          payload = undefined;
        }
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(payload as T);
          return;
        }
        reject(
          rejectUnauthorized(spec, apiErrorFromResponse(xhr.status, payload, parseHeaders(xhr))),
        );
      };

      spec.signal?.addEventListener("abort", abort, { once: true });
      xhr.send(spec.form);
    })().catch((error) => {
      cleanup();
      reject(error);
    });

    return promise;
  }

  return {
    request,
    upload,
    setUnauthorizedHandler(handler: UnauthorizedHandler | undefined) {
      unauthorizedHandler = handler;
    },
  };
}

function parseHeaders(xhr: XMLHttpRequest): Headers {
  const headers = new Headers();
  for (const line of xhr
    .getAllResponseHeaders()
    .trim()
    .split(/[\r\n]+/)) {
    const index = line.indexOf(":");
    if (index > 0) headers.append(line.slice(0, index).trim(), line.slice(index + 1).trim());
  }
  return headers;
}
