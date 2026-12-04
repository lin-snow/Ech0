// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { ApiError, FILE_BASE } from './client'

interface StorageWire {
  id: string
  type: string
  label?: string
  enabled: boolean
  ready: boolean
  max_object_size?: number
}

interface StorageListWire {
  storages?: StorageWire[]
}

export interface StorageMount {
  id: string
  type: string
  label: string
  enabled: boolean
  ready: boolean
  maxObjectSize: number
}

function toMount(wire: StorageWire): StorageMount {
  return {
    id: wire.id,
    type: wire.type,
    label: wire.label || '',
    enabled: Boolean(wire.enabled),
    ready: Boolean(wire.ready),
    maxObjectSize: Number(wire.max_object_size || 0),
  }
}

async function list(path: string): Promise<StorageMount[]> {
  const response = await fetch(`${FILE_BASE}${path}`, {
    credentials: 'include',
    headers: { Accept: 'application/json' },
  })
  const body = (await response.json().catch(() => null)) as
    (StorageListWire & { code?: number; message?: string }) | null
  if (!response.ok) {
    throw new ApiError(
      response.status,
      body?.code ?? 13,
      body?.message || response.statusText || 'request failed',
    )
  }
  return (body?.storages ?? []).map(toMount)
}

/** Every mount, including disabled ones. Admin configuration view. */
export function listStorages(): Promise<StorageMount[]> {
  return list('/storages')
}

/** Enabled mounts that can accept a new object. Uploader menu. */
export function listUploadStorages(): Promise<StorageMount[]> {
  return list('/files/storages')
}
