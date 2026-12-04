// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { ref, type Ref } from 'vue'
import { uploadFiles } from '@/api'
import type { Ech0File } from '@/api'
import { formatBytes } from '@/utils/file'
import { i18n } from '@/locales'
import { compressImage } from './compress'

export const UPLOAD_STATUS = {
  PENDING: 'pending',
  COMPRESSING: 'compressing',
  UPLOADING: 'uploading',
  SUCCESS: 'success',
  ERROR: 'error',
  CANCELLED: 'cancelled',
} as const

export type UploadStatus = (typeof UPLOAD_STATUS)[keyof typeof UPLOAD_STATUS]

export interface QueueItem {
  id: string
  file: File
  preview: string
  status: UploadStatus
  progress: number
  error: string
  /** Server file once the bytes landed. */
  result?: Ech0File
  /** True for an attachment that already existed on the server. */
  hydrated: boolean
  compressionAttempted: boolean
  originalSize: number
}

export interface UploadOptions {
  enableCompressor?: Ref<boolean> | boolean
  allowedTypes?: string[]
  maxFiles?: number
  maxFileSize?: number
  concurrency?: number
  storageId?: Ref<string | undefined> | string
  /** Called whenever the queue drains, with every successful result so far. */
  onAllComplete?: (results: Ech0File[]) => void
}

function matchesType(file: File, patterns: string[]): boolean {
  if (patterns.length === 0) return true
  return patterns.some((pattern) => {
    if (pattern.endsWith('/*')) return file.type.startsWith(pattern.slice(0, -1))
    return file.type === pattern
  })
}

export function useUpload(options: UploadOptions = {}) {
  const items = ref<QueueItem[]>([])
  const isUploading = ref(false)
  const totalActive = ref(0)

  const limit = options.concurrency ?? 3
  const controllers = new Map<string, AbortController>()
  let seq = 0

  const successful = () =>
    items.value.filter((item) => item.status === UPLOAD_STATUS.SUCCESS && item.result)

  const notifyComplete = () => {
    if (isUploading.value) return
    if (items.value.some((item) => item.status !== UPLOAD_STATUS.SUCCESS)) return
    options.onAllComplete?.(successful().map((item) => item.result!))
  }

  const activeCount = () =>
    items.value.filter(
      (item) =>
        item.status === UPLOAD_STATUS.UPLOADING || item.status === UPLOAD_STATUS.COMPRESSING,
    ).length

  async function process(item: QueueItem) {
    const compressor = options.enableCompressor
    const compress = typeof compressor === 'boolean' ? compressor : !!compressor?.value
    const controller = new AbortController()
    controllers.set(item.id, controller)

    try {
      let payload = item.file
      if (compress && payload.type.startsWith('image/')) {
        item.status = UPLOAD_STATUS.COMPRESSING
        item.compressionAttempted = true
        handlerProgress()
        payload = await compressImage(payload)
        item.file = payload
      }

      item.status = UPLOAD_STATUS.UPLOADING
      item.progress = 0
      handlerProgress()
      const storageId =
        typeof options.storageId === 'string' ? options.storageId : options.storageId?.value
      if (!storageId) throw new Error(String(i18n.global.t('storagePicker.choose')))
      const [uploaded] = await uploadFiles([payload], {
        storageId: storageId || undefined,
        signal: controller.signal,
        onProgress: (percent) => {
          item.progress = percent
        },
      })
      if (!uploaded) throw new Error('empty upload response')
      item.result = uploaded
      item.status = UPLOAD_STATUS.SUCCESS
      item.progress = 100
    } catch (error) {
      if (controller.signal.aborted) {
        item.status = UPLOAD_STATUS.CANCELLED
      } else {
        item.status = UPLOAD_STATUS.ERROR
        item.error =
          error instanceof Error ? error.message : String(i18n.global.t('uploader.statusError'))
      }
    } finally {
      controllers.delete(item.id)
      handlerProgress()
      void pump()
    }
  }

  function handlerProgress() {
    totalActive.value = activeCount()
    isUploading.value = items.value.some(
      (item) =>
        item.status === UPLOAD_STATUS.PENDING ||
        item.status === UPLOAD_STATUS.UPLOADING ||
        item.status === UPLOAD_STATUS.COMPRESSING,
    )
    notifyComplete()
  }

  let pumping = false
  async function pump() {
    if (pumping) return
    pumping = true
    try {
      while (activeCount() < limit) {
        const next = items.value.find((item) => item.status === UPLOAD_STATUS.PENDING)
        if (!next) break
        void process(next)
      }
    } finally {
      pumping = false
    }
  }

  function addFiles(files: File[]) {
    const maxFiles = options.maxFiles ?? Number.POSITIVE_INFINITY
    for (const file of files) {
      if (items.value.length >= maxFiles) {
        return
      }
      if (!matchesType(file, options.allowedTypes ?? [])) continue
      if (options.maxFileSize && file.size > options.maxFileSize) {
        items.value.push({
          id: `upload-${++seq}`,
          file,
          preview: file.type.startsWith('image/') ? URL.createObjectURL(file) : '',
          status: UPLOAD_STATUS.ERROR,
          progress: 0,
          error: String(
            i18n.global.t('uploader.fileTooLarge', {
              max: formatBytes(options.maxFileSize),
            }),
          ),
          hydrated: false,
          compressionAttempted: false,
          originalSize: file.size,
        })
        continue
      }
      items.value.push({
        id: `upload-${++seq}`,
        file,
        preview: file.type.startsWith('image/') ? URL.createObjectURL(file) : '',
        status: UPLOAD_STATUS.PENDING,
        progress: 0,
        error: '',
        hydrated: false,
        compressionAttempted: false,
        originalSize: file.size,
      })
    }
    handlerProgress()
    void pump()
  }

  /** Mirrors server attachments into the queue without re-uploading them. */
  function hydrate(files: Ech0File[]) {
    const present = new Set(
      items.value.filter((item) => item.hydrated && item.result).map((item) => item.result!.id),
    )
    for (const file of files) {
      if (present.has(file.id)) continue
      items.value.push({
        id: `hydrated-${file.id}`,
        file: new File([], file.name, { type: file.contentType }),
        preview: '',
        status: UPLOAD_STATUS.SUCCESS,
        progress: 100,
        error: '',
        result: file,
        hydrated: true,
        compressionAttempted: false,
        originalSize: file.size,
      })
    }
    handlerProgress()
  }

  function retry(id: string) {
    const item = items.value.find((entry) => entry.id === id)
    if (!item || item.hydrated) return
    item.status = UPLOAD_STATUS.PENDING
    item.error = ''
    item.progress = 0
    handlerProgress()
    void pump()
  }

  function remove(id: string) {
    const index = items.value.findIndex((item) => item.id === id)
    if (index < 0) return
    const [item] = items.value.splice(index, 1)
    if (item?.preview) URL.revokeObjectURL(item.preview)
    controllers.get(id)?.abort()
    handlerProgress()
  }

  function moveItem(fromId: string, toId: string) {
    const from = items.value.findIndex((item) => item.id === fromId)
    const to = items.value.findIndex((item) => item.id === toId)
    if (from < 0 || to < 0 || from === to) return
    const [moved] = items.value.splice(from, 1)
    if (!moved) return
    items.value.splice(to, 0, moved)
  }

  function cancelAll() {
    for (const controller of controllers.values()) controller.abort()
    controllers.clear()
  }

  return {
    items,
    isUploading,
    totalActive,
    addFiles,
    hydrate,
    retry,
    remove,
    moveItem,
    cancelAll,
  }
}
