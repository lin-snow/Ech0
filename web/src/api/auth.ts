// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { isUnauthorized, request } from './client'
import type { AuthMethods, Credential, Session } from './types'

export interface RegisterInput {
  username: string
  password: string
  email?: string
  locale?: string
  timezone?: string
  captchaToken?: string
}

export function login(username: string, password: string, captchaToken?: string): Promise<Session> {
  return request<{ session: Session }>('POST', '/auth/login', {
    body: captchaToken ? { username, password, captchaToken } : { username, password },
  }).then((response) => response.session)
}

export function register(input: RegisterInput): Promise<Session> {
  return request<{ session: Session }>('POST', '/auth/register', {
    body: input,
  }).then((response) => response.session)
}

export async function logout(): Promise<void> {
  await request('POST', '/auth/logout')
}

/** Resolves the cookie session; anonymous visitors get null instead of an error. */
export async function getSession(): Promise<Session | null> {
  try {
    const response = await request<{ session: Session }>('GET', '/auth/session')
    return response.session
  } catch (error) {
    if (isUnauthorized(error)) return null
    throw error
  }
}

export function changePassword(currentPassword: string, newPassword: string): Promise<Session> {
  return request<{ session: Session }>('POST', '/auth/password', {
    body: { currentPassword, newPassword },
  }).then((response) => response.session)
}

export function listCredentials(): Promise<{ items: Credential[]; currentId: string }> {
  return request<{ items: Credential[]; currentId: string }>('GET', '/auth/credentials')
}

export function createToken(input: {
  name: string
  scopes?: string[]
  audience?: string
  expiresInDays?: number
}): Promise<{ token: string; credential: Credential }> {
  return request('POST', '/auth/tokens', { body: input })
}

export function revokeCredential(id: string): Promise<void> {
  return request('DELETE', `/auth/credentials/${encodeURIComponent(id)}`)
}

export function listAuthMethods(): Promise<AuthMethods> {
  return request<{ methods: AuthMethods }>('GET', '/auth/methods').then((r) => r.methods)
}

export type PasskeyOptions = Record<string, unknown>

export function beginPasskeyRegistration(): Promise<{
  ceremonyId: string
  options: PasskeyOptions
}> {
  return request('POST', '/auth/passkey/register:begin')
}

export function finishPasskeyRegistration(
  ceremonyId: string,
  credential: Record<string, unknown>,
): Promise<void> {
  return request('POST', '/auth/passkey/register:finish', {
    body: { ceremonyId, credential },
  })
}

export function beginPasskeyLogin(username = ''): Promise<{
  ceremonyId: string
  options: PasskeyOptions
}> {
  return request('POST', '/auth/passkey/login:begin', { body: { username } })
}

export function finishPasskeyLogin(
  ceremonyId: string,
  credential: Record<string, unknown>,
): Promise<Session> {
  return request<{ session: Session }>('POST', '/auth/passkey/login:finish', {
    body: { ceremonyId, credential },
  }).then((r) => r.session)
}

export interface DeviceAuthorization {
  deviceCode: string
  userCode: string
  verificationUri: string
  expiresIn: number
  interval: number
}

export function startDeviceAuthorization(): Promise<DeviceAuthorization> {
  return request('POST', '/auth/device:start')
}

export type DevicePollStatus = 'authorization_pending' | 'slow_down' | 'approved' | 'expired'

export function pollDeviceToken(deviceCode: string): Promise<{
  status: DevicePollStatus
  token: string
  credential?: Credential
  retryAfter: number
}> {
  return request('POST', '/auth/device:poll', { body: { deviceCode } })
}

export function approveDevice(userCode: string): Promise<void> {
  return request('POST', '/auth/device:approve', { body: { userCode } })
}
