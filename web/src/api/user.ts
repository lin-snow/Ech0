// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { request } from './client'
import type { PageQuery, Role, User, UserStatus } from './types'

export function listUsers(
  query: PageQuery = {},
): Promise<{ items: User[]; nextPageToken: string }> {
  return request('GET', '/users', {
    query: { pageSize: query.pageSize, pageToken: query.pageToken },
  })
}

export interface CurrentUserInput {
  username: string
  email?: string
  avatarFileId?: string
  locale?: string
  timezone?: string
  expectedVersion?: string
}

export function updateCurrentUser(input: CurrentUserInput): Promise<User> {
  return request<{ user: User }>('PUT', '/users/me', {
    body: {
      username: input.username,
      email: input.email ?? '',
      avatarFileId: input.avatarFileId ?? '',
      locale: input.locale ?? '',
      timezone: input.timezone ?? '',
      expectedVersion: input.expectedVersion,
    },
  }).then((r) => r.user)
}

export interface UserStatusInput {
  status: UserStatus
  expectedVersion?: string
}

export function updateUserStatus(id: string, input: UserStatusInput): Promise<void> {
  return request('PUT', `/users/${encodeURIComponent(id)}/status`, { body: input })
}

export interface UserRoleInput {
  role: Exclude<Role, 'owner'>
  expectedVersion?: string
}

export function updateUserRole(id: string, input: UserRoleInput): Promise<void> {
  return request('PUT', `/users/${encodeURIComponent(id)}/role`, { body: input })
}

export function transferOwnership(id: string, expectedVersion?: string): Promise<void> {
  return request('POST', `/users/${encodeURIComponent(id)}:transferOwnership`, {
    body: { expectedVersion },
  })
}
