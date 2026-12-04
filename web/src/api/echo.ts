// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { request } from './client'
import type {
  Echo,
  EchoExtensionDraft,
  EchoVisibilityFilter,
  ReactionCount,
  ReactionEmoji,
  ReactionKey,
  Tag,
  Visibility,
} from './types'

export type DateInput = string | number | Date

function toRFC3339(value: DateInput | undefined): string | undefined {
  if (value === undefined) return undefined
  const date = value instanceof Date ? value : new Date(value)
  return Number.isNaN(date.getTime()) ? undefined : date.toISOString()
}

export interface EchoQuery {
  pageSize?: number
  pageToken?: string
  search?: string
  tagIds?: string[]
  sortBy?: string
  sortOrder?: 'asc' | 'desc'
  dateFrom?: DateInput
  dateTo?: DateInput
  visibility?: EchoVisibilityFilter
  mine?: boolean
}

export interface EchoDraft {
  content: string
  echoFiles?: { fileId: string; position: number }[]
  layout?: string
  visibility?: Visibility
  extension?: EchoExtensionDraft | null
  tagIds?: string[]
  createdAt?: DateInput
}

function toInput(draft: EchoDraft): Record<string, unknown> {
  return {
    content: draft.content,
    echoFiles: draft.echoFiles ?? [],
    layout: draft.layout ?? '',
    visibility: draft.visibility ?? '',
    extension: draft.extension
      ? {
          type: draft.extension.type,
          schemaVersion: 1,
          payload: draft.extension.payload,
        }
      : undefined,
    tagIds: draft.tagIds ?? [],
    createdAt: toRFC3339(draft.createdAt),
  }
}

export function listEchos(query: EchoQuery = {}): Promise<{
  items: Echo[]
  nextPageToken: string
}> {
  return request('POST', '/echo:query', {
    body: {
      pageSize: query.pageSize,
      pageToken: query.pageToken,
      search: query.search,
      tagIds: query.tagIds ?? [],
      sortBy: query.sortBy ?? '',
      sortOrder: query.sortOrder ?? '',
      dateFrom: toRFC3339(query.dateFrom),
      dateTo: toRFC3339(query.dateTo),
      visibility:
        query.visibility === 'all' || query.visibility === undefined ? '' : query.visibility,
      mine: query.mine ?? false,
    },
  })
}

export function createEcho(draft: EchoDraft): Promise<Echo> {
  return request<{ echo: Echo }>('POST', '/echo', { body: toInput(draft) }).then((r) => r.echo)
}

export function getEcho(id: string): Promise<Echo> {
  return request<{ echo: Echo }>('GET', `/echo/${encodeURIComponent(id)}`).then((r) => r.echo)
}

export function updateEcho(
  id: string,
  draft: EchoDraft,
  expectedVersion?: string,
): Promise<Echo> {
  return request<{ echo: Echo }>('PUT', `/echo/${encodeURIComponent(id)}`, {
    body: toInput(draft),
    query: { expectedVersion },
  }).then((r) => r.echo)
}

export function deleteEcho(id: string): Promise<void> {
  return request('DELETE', `/echo/${encodeURIComponent(id)}`)
}

export function getRandomEcho(): Promise<Echo> {
  return request<{ echo: Echo }>('GET', '/echo:random').then((r) => r.echo)
}

export function addReaction(id: string, type: ReactionKey) {
  return request<{ items: ReactionCount[] }>(
    'PUT',
    `/echo/${encodeURIComponent(id)}/reactions/${encodeURIComponent(type)}`,
  ).then((r) => r.items)
}

export function removeReaction(id: string, type: ReactionKey) {
  return request<{ items: ReactionCount[] }>(
    'DELETE',
    `/echo/${encodeURIComponent(id)}/reactions/${encodeURIComponent(type)}`,
  ).then((r) => r.items)
}

export function listReactionCatalog() {
  return request<{ items: ReactionEmoji[] }>('GET', '/reactions').then(
    (r) => r.items,
  )
}

export function listTags(): Promise<{ items: Tag[] }> {
  return request('GET', '/tags')
}

export function createTag(name: string): Promise<Tag> {
  return request<{ tag: Tag }>('POST', '/tags', { body: { name } }).then((r) => r.tag)
}

export function deleteTag(id: string): Promise<void> {
  return request('DELETE', `/tags/${encodeURIComponent(id)}`)
}
