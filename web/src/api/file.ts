// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { ApiError, FILE_BASE, fileContentURL, request } from './client'
import type { Ech0File, PageQuery, StoredFile } from './types'

interface FileWire {
  id: string
  kind: 'managed' | 'linked'
  name: string
  size: number
  content_type: string
  url?: string
  etag: string
  created_at: string
}

function toFile(wire: FileWire): Ech0File {
  return {
    id: wire.id,
    kind: wire.kind,
    name: wire.name,
    size: wire.size,
    contentType: wire.content_type,
    url: wire.url || '',
    etag: wire.etag,
    createdAt: wire.created_at,
  }
}

export { fileContentURL }

export function listFiles(
  query: PageQuery & { search?: string; status?: string } = {},
): Promise<{ items: StoredFile[]; nextPageToken: string }> {
  return request('GET', '/files', {
    query: {
      pageSize: query.pageSize,
      pageToken: query.pageToken,
      search: query.search,
      status: query.status,
    },
  })
}

export function getFile(id: string) {
  return request<{ file: StoredFile }>(
    'GET',
    `/files/${encodeURIComponent(id)}`,
  ).then((r) => r.file)
}

export function renameFile(id: string, name: string) {
  return request<{ file: StoredFile }>(
    'PATCH',
    `/files/${encodeURIComponent(id)}`,
    { body: { name } },
  ).then((r) => r.file)
}

export function deleteFile(id: string): Promise<void> {
  return request('DELETE', `/files/${encodeURIComponent(id)}`)
}

/** Registers an upstream URL as a linked file. No bytes pass through Ech0. */
export function createLink(input: {
  url: string
  name?: string
  contentType?: string
}): Promise<Ech0File> {
  return request<FileWire>('POST', '/files/links', {
    body: {
      url: input.url,
      name: input.name || undefined,
      content_type: input.contentType || undefined,
    },
  }).then(toFile)
}

export interface UploadOptions {
  storageId?: string
  onProgress?: (percent: number) => void
  signal?: AbortSignal
}

/**
 * Uploads bytes through the multipart HTTP surface. The JSON gateway never
 * carries bytes, so this one call bypasses /api/v1.
 */
export function uploadFiles(files: File[], options: UploadOptions = {}): Promise<Ech0File[]> {
  const form = new FormData()
  for (const file of files) form.append('file', file, file.name)
  if (options.storageId) form.append('storage_id', options.storageId)

  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', `${FILE_BASE}/files/upload`)
    xhr.withCredentials = true
    xhr.responseType = 'json'
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) {
        options.onProgress?.(Math.round((event.loaded / event.total) * 100))
      }
    }
    xhr.onerror = () => reject(new ApiError(0, 14, 'network error'))
    xhr.onabort = () => reject(new ApiError(0, 1, 'upload aborted'))
    xhr.onload = () => {
      const body = xhr.response as
        | { files?: FileWire[]; code?: number; message?: string; details?: unknown[] }
        | null
      if (xhr.status >= 200 && xhr.status < 300 && body?.files) {
        options.onProgress?.(100)
        resolve(body.files.map(toFile))
        return
      }
      reject(
        new ApiError(xhr.status, body?.code ?? 13, body?.message || xhr.statusText, ''),
      )
    }
    options.signal?.addEventListener('abort', () => xhr.abort(), { once: true })
    xhr.send(form)
  })
}
