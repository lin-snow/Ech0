import type { HttpMethod } from "@ech0/api-contract";

export type { HttpMethod };

export type QueryValue =
  | string
  | number
  | boolean
  | null
  | undefined
  | readonly (string | number | boolean)[];

export type Query = Record<string, QueryValue>;

export type HeaderSource = HeadersInit | (() => HeadersInit | Promise<HeadersInit>);

export interface RequestSpec {
  method: HttpMethod;
  path: string;
  query?: Query;
  body?: unknown;
  bodyInit?: BodyInit;
  headers?: HeaderSource;
  credentials?: RequestCredentials;
  signal?: AbortSignal | null;
  timeoutMs?: number;
  skipUnauthorizedHandler?: boolean;
}

export interface UploadSpec {
  path: string;
  form: FormData;
  headers?: HeaderSource;
  credentials?: RequestCredentials;
  signal?: AbortSignal | null;
  timeoutMs?: number;
  onProgress?: (percent: number) => void;
  skipUnauthorizedHandler?: boolean;
}

export type UnauthorizedHandler = () => void;

export interface ApiTransport {
  request<T>(spec: RequestSpec): Promise<T>;
  upload<T>(spec: UploadSpec): Promise<T>;
  setUnauthorizedHandler(handler: UnauthorizedHandler | undefined): void;
}

export interface HttpTransportOptions {
  /** Deployment prefix only. Resource paths already carry `/api/v1` or `/files`. */
  baseURL?: string;
  /** Cookie session default is `include`; a configured token flips it to `omit`. */
  credentials?: RequestCredentials;
  /** A bearer token, or a callback for a rotating token. */
  getToken?: () => string | null | Promise<string | null>;
  headers?: HeaderSource;
  fetch?: typeof fetch;
  onUnauthorized?: UnauthorizedHandler;
  timeoutMs?: number;
}

export interface UploadOptions {
  signal?: AbortSignal | null;
  onProgress?: (percent: number) => void;
}

export type ApiContext = Pick<ApiTransport, "request" | "upload">;
