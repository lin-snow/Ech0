// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { fileContentURL } from '@/api'

/**
 * Resolves an avatar/logo reference: a file id goes through the content
 * gateway, an absolute or root-relative URL is used as-is.
 */
export function resolveAvatarUrl(raw?: string | null, fallback = '/Ech0.svg'): string {
  const value = String(raw ?? '').trim()
  if (!value || value === 'Ech0.svg' || value === '/Ech0.svg') return fallback
  if (/^https?:\/\//i.test(value)) return value
  if (value.startsWith('/')) return value
  return fileContentURL(value)
}
