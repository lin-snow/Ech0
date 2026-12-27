// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { FILE_CATEGORY, FILE_STORAGE_TYPE, type FileCategory } from '@/constants/file'
import { timeValueToMs } from '@/utils/timeValue'

export const CONNECT_PROTOCOL_V1 = 'ech0-connect/1'
export const CONNECT_PROTOCOL_LEGACY = 'legacy'

const MAX_LOGO_URL_LEN = 2048

export interface V1PeerProfile {
  protocol?: string
  endpointId?: string
  url?: string
  name?: string
  title?: string
  description?: string
  logoUrl?: string
  version?: string
  locale?: string
}

/** The subset of MotionMeta both a still and a movie may carry. */
export interface V1MotionMeta {
  /** `pair` for a still plus movie, `single` for an Android motion photo. */
  family?: string
  role?: string
  /** protojson emits `groupId`; snapshots from older peers may use `group_id`. */
  groupId?: string
  group_id?: string
}

interface V1File {
  id?: string
  label?: string
  mimeType?: string
  sizeBytes?: number
  externalUrl?: string
  meta?: {
    image?: { width?: number; height?: number; motion?: V1MotionMeta | null }
    video?: { width?: number; height?: number; motion?: V1MotionMeta | null }
  }
  createTime?: string
}

interface V1Attachment {
  position?: number
  file?: V1File
  isCover?: boolean
}

interface V1TagRef {
  id?: string
  label?: string
}

interface V1Echo {
  id?: string
  authorId?: string
  authorUsername?: string
  authorNickname?: string
  content?: string
  layout?: string
  visibility?: string
  attachments?: V1Attachment[]
  tags?: V1TagRef[]
  extension?: {
    type?: string
    payload?: Record<string, unknown>
  }
  createTime?: string
  updateTime?: string
}

interface V1ListEchoesResponse {
  echoes?: V1Echo[]
  nextPageToken?: string
}

export interface PeerEchoesPageResult {
  items: App.Api.Hub.Echo[]
  nextPageToken: string
  hasMore: boolean
}

export function normalizeBaseUrl(raw: string): string {
  return raw.trim().replace(/\/+$/, '')
}

export function sanitizePeerLogoUrl(raw: string | undefined, baseUrl: string): string {
  const trimmed = raw?.trim() ?? ''
  if (!trimmed || trimmed.length > MAX_LOGO_URL_LEN || trimmed.includes('\\')) {
    return `${normalizeBaseUrl(baseUrl)}/Ech0.svg`
  }
  if (trimmed.startsWith('/') && !trimmed.startsWith('//')) {
    return `${normalizeBaseUrl(baseUrl)}${trimmed}`
  }
  try {
    const u = new URL(trimmed)
    if ((u.protocol !== 'http:' && u.protocol !== 'https:') || u.username || u.password) {
      return `${normalizeBaseUrl(baseUrl)}/Ech0.svg`
    }
    return u.toString()
  } catch {
    return `${normalizeBaseUrl(baseUrl)}/Ech0.svg`
  }
}

function inferFileCategory(file: V1File): FileCategory {
  if (file.meta?.image) return FILE_CATEGORY.IMAGE
  if (file.meta?.video) return FILE_CATEGORY.VIDEO
  const mime = (file.mimeType ?? '').toLowerCase()
  if (mime.startsWith('image/')) return FILE_CATEGORY.IMAGE
  if (mime.startsWith('audio/')) return FILE_CATEGORY.AUDIO
  if (mime.startsWith('video/')) return FILE_CATEGORY.VIDEO
  if (mime === 'application/pdf' || mime.startsWith('text/')) return FILE_CATEGORY.DOCUMENT
  return FILE_CATEGORY.FILE
}

function resolveV1FileUrl(file: V1File, fileId: string, base: string): string {
  const externalUrl = file.externalUrl?.trim() ?? ''
  return externalUrl || `${base}/files/${encodeURIComponent(fileId)}/content`
}

function motionGroupId(motion: V1MotionMeta | null | undefined): string | undefined {
  const group = motion?.groupId?.trim() || motion?.group_id?.trim() || ''
  return group === '' ? undefined : group
}

function isPairedStill(motion: V1MotionMeta): boolean {
  return motion.family === 'pair' || motion.role === 'still'
}

function embeddedMotionHref(src: string): string {
  return `${src}${src.includes('?') ? '&' : '?'}motion=true`
}

async function fetchJsonWithTimeout(
  url: string,
  init: RequestInit,
  timeoutMs: number,
): Promise<{ ok: boolean; status: number; text: string }> {
  const controller = new AbortController()
  const timer = globalThis.setTimeout(() => controller.abort(), timeoutMs)
  try {
    const res = await fetch(url, {
      ...init,
      credentials: 'omit',
      signal: controller.signal,
    })
    const text = await res.text()
    return { ok: res.ok, status: res.status, text }
  } finally {
    globalThis.clearTimeout(timer)
  }
}

function parseV1Profile(
  rawText: string,
  base: string,
): { info: App.Api.Hub.HubItemInfo | null; canFallback: boolean } {
  let profile: V1PeerProfile
  try {
    profile = JSON.parse(rawText) as V1PeerProfile
  } catch {
    // Older OSS instances may return SPA HTML (HTTP 200) for unknown /api/v1/* paths.
    return { info: null, canFallback: true }
  }
  if (!profile || typeof profile !== 'object') {
    return { info: null, canFallback: true }
  }
  if (!profile.protocol) {
    return { info: null, canFallback: true }
  }
  if (profile.protocol !== CONNECT_PROTOCOL_V1) {
    return { info: null, canFallback: false }
  }
  const endpointId = profile.endpointId?.trim() ?? ''
  const profileUrl = profile.url ? normalizeBaseUrl(profile.url) : ''
  if (!endpointId || !profileUrl || profileUrl !== base) {
    // Explicit v1 protocol with invalid identity/url must never silently downgrade.
    return { info: null, canFallback: false }
  }
  return {
    canFallback: false,
    info: {
      server_name: profile.name?.trim() || profile.title?.trim() || 'Ech0',
      server_url: base,
      logo: sanitizePeerLogoUrl(profile.logoUrl, base),
      total_echos: 0,
      today_echos: 0,
      sys_username: '',
      version: profile.version ?? '',
      protocol: CONNECT_PROTOCOL_V1,
      endpoint_id: endpointId,
      description: profile.description ?? '',
      locale: profile.locale ?? '',
    },
  }
}

async function fetchLegacyProfile(
  base: string,
  timeoutMs: number,
): Promise<App.Api.Hub.HubItemInfo | null> {
  const res = await fetchJsonWithTimeout(`${base}/api/connect`, { method: 'GET' }, timeoutMs)
  if (!res.ok) return null
  const json = JSON.parse(res.text) as App.Api.Response<App.Api.Hub.HubItemInfo>
  if (json?.code !== 1 || !json.data) return null
  return {
    ...json.data,
    server_url: normalizeBaseUrl(json.data.server_url || base),
    logo: sanitizePeerLogoUrl(json.data.logo, base),
    protocol: json.data.protocol || CONNECT_PROTOCOL_LEGACY,
  }
}

/**
 * Fetches a peer's identity directly from the browser using CORS-safe anonymous
 * requests (`credentials: 'omit'`). Tries `ech0-connect/1` first (unless the
 * caller already knows the peer is legacy) and falls back to `/api/connect`.
 */
export async function fetchPeerProfile(
  baseUrl: string,
  options?: { knownProtocol?: string; timeoutMs?: number },
): Promise<App.Api.Hub.HubItemInfo | null> {
  const base = normalizeBaseUrl(baseUrl)
  const timeoutMs = options?.timeoutMs ?? 5000

  try {
    if (options?.knownProtocol === CONNECT_PROTOCOL_LEGACY) {
      return await fetchLegacyProfile(base, timeoutMs)
    }

    const v1Res = await fetchJsonWithTimeout(
      `${base}/api/v1/connect/profile`,
      { method: 'GET', headers: { Accept: 'application/json' } },
      timeoutMs,
    )
    if (v1Res.ok) {
      const { info, canFallback } = parseV1Profile(v1Res.text, base)
      if (info) return info
      if (!canFallback) return null
    } else if (v1Res.status !== 404 && v1Res.status !== 405) {
      return null
    }

    if (options?.knownProtocol === CONNECT_PROTOCOL_V1) {
      return null
    }
    return await fetchLegacyProfile(base, timeoutMs)
  } catch {
    return null
  }
}

export function mapV1EchoToHubEcho(
  echo: V1Echo,
  baseUrl: string,
  info?: App.Api.Hub.HubItemInfo,
): App.Api.Hub.Echo | null {
  if (!echo.id) return null
  if (echo.visibility && echo.visibility !== 'public') return null

  const base = normalizeBaseUrl(baseUrl)
  const createdAt = echo.createTime ?? ''
  const createdTs = timeValueToMs(createdAt)

  const echoFiles: App.Api.Ech0.EchoFile[] | undefined = echo.attachments?.length
    ? (() => {
        const ordered = echo.attachments
          .map((attachment, index) => ({ attachment, index }))
          .sort(
            (a, b) =>
              (a.attachment.position ?? 0) - (b.attachment.position ?? 0) || a.index - b.index,
          )
          .map(({ attachment }) => attachment)

        // Ported from commercial media.ts: paired clips may appear before their still.
        const pairClips = new Map<string, string>()
        const stillGroups = new Set<string>()
        for (const att of ordered) {
          const f = att.file
          if (!f?.id) continue
          const cat = inferFileCategory(f)
          if (cat === FILE_CATEGORY.VIDEO) {
            const group = motionGroupId(f.meta?.video?.motion)
            if (group) pairClips.set(group, resolveV1FileUrl(f, f.id, base))
          } else if (cat === FILE_CATEGORY.IMAGE) {
            const group = motionGroupId(f.meta?.image?.motion)
            if (group) stillGroups.add(group)
          }
        }

        const resolved: App.Api.Ech0.EchoFile[] = []

        ordered.forEach((att, index) => {
          const f = att.file
          if (!f || (!f.id && !f.externalUrl)) return
          const fileId = f.id ?? `${echo.id}-${index}`
          const category = inferFileCategory(f)
          const src = resolveV1FileUrl(f, fileId, base)
          const externalUrl = f.externalUrl?.trim() ?? ''

          if (category === FILE_CATEGORY.IMAGE) {
            const imageMeta = f.meta?.image
            const motion = imageMeta?.motion
            const group = motionGroupId(motion)
            let liveVideoUrl: string | undefined
            if (motion) {
              if (isPairedStill(motion) || (group !== undefined && pairClips.has(group))) {
                liveVideoUrl = group ? pairClips.get(group) : undefined
              } else {
                liveVideoUrl = embeddedMotionHref(src)
              }
            }
            resolved.push({
              id: fileId,
              echo_id: echo.id!,
              file_id: fileId,
              sort_order: att.position ?? index,
              file: {
                id: fileId,
                key: fileId,
                storage_type: externalUrl ? FILE_STORAGE_TYPE.EXTERNAL : FILE_STORAGE_TYPE.LOCAL,
                url: src,
                name: f.label,
                content_type: f.mimeType,
                size: f.sizeBytes,
                category,
                width: imageMeta?.width,
                height: imageMeta?.height,
                live_photo: Boolean(motion && liveVideoUrl),
                live_video_url: liveVideoUrl,
              },
            })
            return
          }

          if (category === FILE_CATEGORY.VIDEO) {
            const videoMeta = f.meta?.video
            const group = motionGroupId(videoMeta?.motion)
            const role = videoMeta?.motion?.role
            // Skip motion clips paired to a Live Photo still (classic uses role="video";
            // newer payloads may use role="motion").
            if (role === 'motion' || (role === 'video' && group && stillGroups.has(group)) || (group && stillGroups.has(group))) {
              return
            }
            resolved.push({
              id: fileId,
              echo_id: echo.id!,
              file_id: fileId,
              sort_order: att.position ?? index,
              file: {
                id: fileId,
                key: fileId,
                storage_type: externalUrl ? FILE_STORAGE_TYPE.EXTERNAL : FILE_STORAGE_TYPE.LOCAL,
                url: src,
                name: f.label,
                content_type: f.mimeType,
                size: f.sizeBytes,
                category,
                width: videoMeta?.width,
                height: videoMeta?.height,
              },
            })
            return
          }

          resolved.push({
            id: fileId,
            echo_id: echo.id!,
            file_id: fileId,
            sort_order: att.position ?? index,
            file: {
              id: fileId,
              key: fileId,
              storage_type: externalUrl ? FILE_STORAGE_TYPE.EXTERNAL : FILE_STORAGE_TYPE.LOCAL,
              url: src,
              name: f.label,
              content_type: f.mimeType,
              size: f.sizeBytes,
              category,
            },
          })
        })

        return resolved.length > 0 ? resolved : undefined
      })()
    : undefined

  const tags: App.Api.Tag[] | undefined = echo.tags?.length
    ? echo.tags
        .filter((t) => Boolean(t.label))
        .map((t, index) => ({
          id: t.id ?? `${echo.id}-tag-${index}`,
          name: t.label!,
          usage_count: 0,
          created_at: 0,
        }))
    : undefined

  const extension: App.Api.Ech0.EchoExtension | null = echo.extension?.type
    ? {
        id: `${echo.id}-ext`,
        echo_id: echo.id,
        type: echo.extension.type as App.Api.Ech0.EchoExtensionType,
        payload: echo.extension.payload ?? {},
      }
    : null

  return {
    id: echo.id,
    content: echo.content ?? '',
    username: echo.authorNickname || echo.authorUsername || '',
    echo_files: echoFiles,
    tags,
    layout: echo.layout || 'waterfall',
    private: false,
    user_id: echo.authorId ?? '',
    extension,
    created_at: createdAt,
    createdTs,
    virtual_key: `${base}-${echo.id}`,
    server_name: info?.server_name || 'Ech0',
    server_url: base,
    logo: info?.logo || `${base}/Ech0.svg`,
    protocol: CONNECT_PROTOCOL_V1,
  }
}

export async function fetchPeerEchoesPage(params: {
  baseUrl: string
  protocol: string
  page: number
  pageSize: number
  pageToken: string
  info?: App.Api.Hub.HubItemInfo
  timeoutMs?: number
}): Promise<PeerEchoesPageResult> {
  const base = normalizeBaseUrl(params.baseUrl)
  const timeoutMs = params.timeoutMs ?? 8000

  if (params.protocol === CONNECT_PROTOCOL_V1) {
    const query = new URLSearchParams({
      visibility: 'public',
      page_size: String(params.pageSize),
    })
    if (params.pageToken) {
      query.set('page_token', params.pageToken)
    }
    const res = await fetchJsonWithTimeout(
      `${base}/api/v1/echoes?${query.toString()}`,
      { method: 'GET', headers: { Accept: 'application/json' } },
      timeoutMs,
    )
    if (!res.ok) {
      throw new Error(`v1 echoes returned HTTP ${res.status}`)
    }
    const data = JSON.parse(res.text) as V1ListEchoesResponse
    const items = (data.echoes ?? [])
      .map((echo) => mapV1EchoToHubEcho(echo, base, params.info))
      .filter((item): item is App.Api.Hub.Echo => item !== null)
      .sort((a, b) => b.createdTs - a.createdTs)
    const nextPageToken = data.nextPageToken ?? ''
    return {
      items,
      nextPageToken,
      hasMore: Boolean(nextPageToken),
    }
  }

  const res = await fetchJsonWithTimeout(
    `${base}/api/echo/page`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ page: params.page, pageSize: params.pageSize }),
    },
    timeoutMs,
  )
  if (!res.ok) {
    throw new Error(`legacy echoes returned HTTP ${res.status}`)
  }
  const data = JSON.parse(res.text) as App.Api.Response<App.Api.Ech0.PaginationResult>
  if (data?.code !== 1) {
    throw new Error(data?.msg || 'legacy echoes invalid response')
  }
  const items = (data.data?.items || [])
    .map((echo: App.Api.Ech0.Echo) => ({
      ...echo,
      createdTs: timeValueToMs(echo.created_at),
      server_name: params.info?.server_name || 'Ech0',
      server_url: base,
      virtual_key: `${base}-${echo.id}`,
      logo: params.info?.logo || `${base}/Ech0.svg`,
      protocol: CONNECT_PROTOCOL_LEGACY,
    }))
    .sort((a, b) => b.createdTs - a.createdTs)

  return {
    items,
    nextPageToken: '',
    hasMore: items.length >= params.pageSize,
  }
}
