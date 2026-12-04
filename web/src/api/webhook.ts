// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { request } from './client'
import type { PageQuery } from './types'
import type { Webhook } from './types'

export function listWebhooks(
  query: PageQuery = {},
): Promise<{ items: Webhook[]; nextPageToken: string }> {
  return request('GET', '/webhooks', {
    query: { pageSize: query.pageSize, pageToken: query.pageToken },
  })
}

export interface WebhookInput {
  name: string
  url: string
  events: string[]
  enabled: boolean
  expectedVersion?: string
}

export function createWebhook(input: WebhookInput): Promise<{ webhook: Webhook; secret: string }> {
  return request('POST', '/webhooks', { body: input })
}

export function updateWebhook(id: string, input: WebhookInput): Promise<Webhook> {
  return request<{ webhook: Webhook }>('PUT', `/webhooks/${encodeURIComponent(id)}`, {
    body: input,
  }).then((r) => r.webhook)
}

export function deleteWebhook(id: string): Promise<void> {
  return request('DELETE', `/webhooks/${encodeURIComponent(id)}`)
}

export function testWebhook(id: string): Promise<{
  ok: boolean
  statusCode: number
  latencyMs: string
  error: string
}> {
  return request('POST', `/webhooks/${encodeURIComponent(id)}:test`)
}

export function rotateWebhookSecret(id: string): Promise<string> {
  return request<{ secret: string }>(
    'POST',
    `/webhooks/${encodeURIComponent(id)}:rotate-secret`,
  ).then((r) => r.secret)
}
