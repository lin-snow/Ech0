// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { request } from './client'
import type {
  AdminComment,
  BatchCommentAction,
  Comment,
  CommentForm,
  CommentInput,
  CommentStatus,
  PageQuery,
} from './types'

export function listEchoComments(echoId: string): Promise<{ items: Comment[] }> {
  return request('GET', `/echo/${encodeURIComponent(echoId)}/comments`)
}

export function listComments(
  query: PageQuery = {},
): Promise<{ items: Comment[]; nextPageToken: string }> {
  return request('GET', '/comments', {
    query: { pageSize: query.pageSize, pageToken: query.pageToken },
  })
}

export interface AdminCommentQuery extends PageQuery {
  status?: CommentStatus | ''
  echoId?: string
  search?: string
  hot?: boolean
}

export function listAdminComments(
  query: AdminCommentQuery = {},
): Promise<{ items: AdminComment[]; nextPageToken: string }> {
  return request('POST', '/comments/admin:query', {
    body: {
      pageSize: query.pageSize,
      pageToken: query.pageToken,
      status: query.status || undefined,
      echoId: query.echoId || undefined,
      search: query.search || undefined,
      hot: query.hot,
    },
  })
}

export function getCommentForm(echoId: string): Promise<CommentForm> {
  return request('GET', '/comments/form', { query: { echoId } })
}

export function createComment(input: CommentInput): Promise<Comment> {
  return request<{ comment: Comment }>('POST', '/comments', { body: input }).then((r) => r.comment)
}

export function updateCommentStatus(
  id: string,
  status: CommentStatus,
  expectedVersion?: string,
): Promise<AdminComment> {
  return request<{ comment: AdminComment }>(
    'PUT',
    `/comments/${encodeURIComponent(id)}/status`,
    { body: { status, expectedVersion } },
  ).then((r) => r.comment)
}

export function updateCommentHot(
  id: string,
  hot: boolean,
  expectedVersion?: string,
): Promise<Comment> {
  return request<{ comment: Comment }>('PUT', `/comments/${encodeURIComponent(id)}/hot`, {
    body: { hot, expectedVersion },
  }).then((r) => r.comment)
}

export function deleteComment(id: string): Promise<void> {
  return request('DELETE', `/comments/${encodeURIComponent(id)}`)
}

export function batchUpdateComments(action: BatchCommentAction, ids: string[]): Promise<void> {
  return request('POST', '/comments:batch', { body: { action, ids } })
}
