// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

// The single transport for the JSON API. The server speaks protojson over the
// gRPC gateway: camelCase fields, RFC 3339 timestamps, uint64 as string, and
// google.rpc.Status for failures. No envelope, no token plumbing: the session
// lives in an HttpOnly cookie, so every request just carries credentials.

export const API_BASE = '/api/v1'
export const FILE_BASE = ''

export class ApiError extends Error {
  readonly status: number
  readonly code: number
  readonly reason: string
  readonly field: string

  constructor(status: number, code: number, message: string, reason = '', field = '') {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.reason = reason
    this.field = field
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError
}

export function isUnauthorized(error: unknown): boolean {
  return isApiError(error) && (error.status === 401 || error.code === 16)
}

type QueryValue = string | number | boolean | null | undefined | readonly (string | number)[]

export interface RequestOptions {
  query?: Record<string, QueryValue>
  body?: unknown
  signal?: AbortSignal
  headers?: Record<string, string>
}

type StatusDetail = {
  '@type'?: string
  reason?: string
  metadata?: Record<string, string>
  fieldViolations?: { field?: string }[]
}

type StatusBody = {
  code?: number
  message?: string
  details?: StatusDetail[]
}

let unauthorizedHandler: (() => void) | null = null

/** Registers the single reaction to an expired or missing session. */
export function onUnauthorized(handler: () => void): void {
  unauthorizedHandler = handler
}

function buildURL(path: string, query?: RequestOptions['query']): string {
  const url = `${API_BASE}${path}`
  if (!query) return url
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null) continue
    if (Array.isArray(value)) {
      for (const item of value) params.append(key, String(item))
    } else {
      params.append(key, String(value))
    }
  }
  const qs = params.toString()
  return qs ? `${url}?${qs}` : url
}

async function readStatus(response: Response): Promise<StatusBody | null> {
  try {
    return (await response.json()) as StatusBody
  } catch {
    return null
  }
}

function toApiError(response: Response, body: StatusBody | null): ApiError {
  const details = body?.details ?? []
  const info = details.find((d) => d['@type']?.endsWith('google.rpc.ErrorInfo'))
  const badRequest = details.find((d) => d['@type']?.endsWith('google.rpc.BadRequest'))
  const field = info?.metadata?.field ?? badRequest?.fieldViolations?.[0]?.field ?? ''
  return new ApiError(
    response.status,
    body?.code ?? 13,
    body?.message || response.statusText || 'request failed',
    info?.reason ?? '',
    field,
  )
}

/** Sends one JSON request and returns the response message. */
export async function request<T>(
  method: string,
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json', ...options.headers }
  let body: BodyInit | undefined
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(options.body)
  }

  const response = await fetch(buildURL(path, options.query), {
    method,
    headers,
    body,
    credentials: 'include',
    signal: options.signal,
  })

  if (!response.ok) {
    const error = toApiError(response, await readStatus(response))
    if (response.status === 401) unauthorizedHandler?.()
    throw error
  }
  if (response.status === 204) return undefined as T
  const text = await response.text()
  if (!text) return undefined as T
  return JSON.parse(text) as T
}

/** Returns the URL that serves a stored file's bytes. */
export function fileContentURL(fileId: string, version?: string): string {
  const url = `${FILE_BASE}/files/${encodeURIComponent(fileId)}/content`
  return version ? `${url}?v=${encodeURIComponent(version)}` : url
}
