// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { request } from './client'
import type {
  PublicSettings,
  SettingGroup,
  SettingKey,
  SettingsValueMap,
} from './types'

export function getPublicSettings(): Promise<PublicSettings> {
  return request('GET', '/settings:public')
}

export function getSettings<K extends SettingKey>(
  key: K,
): Promise<SettingGroup & { value: SettingsValueMap[K] }> {
  return request<SettingGroup>('GET', `/settings/${encodeURIComponent(key)}`) as Promise<
    SettingGroup & { value: SettingsValueMap[K] }
  >
}

export interface UpdateSettingsOptions {
  /** Erase one secret field (single-secret groups). */
  clearSecret?: boolean
  /** Erase several secret fields by name. */
  clearSecrets?: string[]
}

export function updateSettings<K extends SettingKey>(
  key: K,
  patch: Partial<SettingsValueMap[K]>,
  options: UpdateSettingsOptions = {},
): Promise<SettingGroup & { value: SettingsValueMap[K] }> {
  return request<SettingGroup>('PATCH', `/settings/${encodeURIComponent(key)}`, {
    query: {
      clear_secret: options.clearSecret ? 'true' : undefined,
      clear_secrets: options.clearSecrets,
    },
    body: patch,
  }) as Promise<SettingGroup & { value: SettingsValueMap[K] }>
}

export function reconcileSettings<K extends SettingKey>(
  key: K,
): Promise<SettingGroup & { value: SettingsValueMap[K] }> {
  return request<SettingGroup>(
    'POST',
    `/settings/${encodeURIComponent(key)}/reconcile`,
  ) as Promise<SettingGroup & { value: SettingsValueMap[K] }>
}
