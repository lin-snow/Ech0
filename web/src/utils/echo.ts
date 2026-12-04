// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { fileContentURL } from '@/api'
import type { Echo, EchoFile } from '@/api'
import { FILE_CATEGORY, type FileCategory } from '@/constants/file'

export interface EchoFileView {
  id: string
  kind: 'managed' | 'linked'
  echoId: string
  fileId: string
  url: string
  name: string
  contentType: string
  category: FileCategory
  size: number
  position: number
  // Compatibility aliases consumed by the media players; the gateway has no
  // provider-specific fields, every file is served through the content gateway.
  echo_id: string
  content_type: string
  width?: number
  height?: number
}

export interface FileSelectorOptions {
  categories?: FileCategory[]
  dedupeBy?: 'id' | 'fileId'
}

export function categoryOfContentType(contentType: string): FileCategory {
  const value = contentType.toLowerCase()
  if (value.startsWith('image/')) return FILE_CATEGORY.IMAGE
  if (value.startsWith('video/')) return FILE_CATEGORY.VIDEO
  if (value.startsWith('audio/')) return FILE_CATEGORY.AUDIO
  return FILE_CATEGORY.FILE
}

export function getEchoFiles(echo?: Echo | null): EchoFileView[] {
  if (!echo) return []
  return (echo.echoFiles ?? []).map((item: EchoFile, index) => {
    const file = item.file
    const id = String(file?.id || item.fileId || '')
    const kind = file?.kind === 'linked' ? 'linked' : 'managed'
    return {
      id,
      kind,
      echoId: echo.id,
      fileId: String(item.fileId || id),
      url: kind === 'linked' ? String(file?.url || '') : id ? fileContentURL(id) : '',
      name: String(file?.name || ''),
      contentType: String(file?.contentType || ''),
      category: categoryOfContentType(String(file?.contentType || '')),
      size: Number(file?.size || 0),
      position: item.position ?? index,
      echo_id: echo.id,
      content_type: String(file?.contentType || ''),
    }
  })
}

export function filterFiles(
  files: EchoFileView[],
  options: FileSelectorOptions = {},
): EchoFileView[] {
  const allowed = options.categories?.length ? new Set(options.categories) : null
  const seen = new Set<string>()
  const result: EchoFileView[] = []
  for (const file of files) {
    if (allowed && !allowed.has(file.category)) continue
    if (options.dedupeBy) {
      const key = file[options.dedupeBy]
      if (key && seen.has(key)) continue
      if (key) seen.add(key)
    }
    result.push(file)
  }
  return result
}

export function getEchoFilesBy(
  echo?: Echo | null,
  options: FileSelectorOptions = {},
): EchoFileView[] {
  return filterFiles(getEchoFiles(echo), options)
}

export const getEchoImages = (echo?: Echo | null) =>
  getEchoFilesBy(echo, { categories: [FILE_CATEGORY.IMAGE] })

const CONTENT_LEADING_LAYOUTS = ['grid', 'horizontal', 'stack']

export function isContentLeadingEcho(echo?: Echo | null): boolean {
  const layout = echo?.layout
  return !!layout && CONTENT_LEADING_LAYOUTS.includes(layout)
}

export function countWords(content: string | null | undefined): number {
  if (!content) return 0
  const stripped = content
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/`[^`]*`/g, ' ')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/[#>*_~`[\]()!\-]+/g, ' ')
    .trim()
  if (!stripped) return 0
  const cjk = stripped.match(/[一-鿿぀-ヿ가-힯]/g)?.length ?? 0
  const ascii = stripped
    .replace(/[一-鿿぀-ヿ가-힯]/g, ' ')
    .split(/\s+/)
    .filter(Boolean).length
  return cjk + ascii
}
