// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { computed, ref } from 'vue'
import type { Ech0File } from '@/api'
import { FILE_CATEGORY, type FileCategory } from '@/constants/file'
import { categoryOfContentType } from '@/utils/echo'
import { theToast } from '@/utils/toast'
import type { Translate } from './types'

type FilesModuleDeps = {
  t: Translate
}

export function useFilesModule({ t }: FilesModuleDeps) {
  const fileUploading = ref<boolean>(false)
  const filesToAdd = ref<Ech0File[]>([])
  const selectedCategory = ref<FileCategory>(FILE_CATEGORY.IMAGE)

  const hasFile = computed(() => filesToAdd.value.length > 0)

  const mediaCategory = computed<FileCategory | null>(() => {
    const first = filesToAdd.value[0]
    return first ? categoryOfContentType(first.contentType) : null
  })

  const effectiveCategory = computed<FileCategory>(
    () => mediaCategory.value ?? selectedCategory.value,
  )

  const setSelectedCategory = (category: FileCategory) => {
    if (mediaCategory.value && mediaCategory.value !== category) {
      theToast.info(t('editor.categoryLockedHint'))
      return
    }
    selectedCategory.value = category
  }

  /** Merges uploader results, preserving the existing order. */
  const setUploadedFiles = (uploaded: Ech0File[]) => {
    const byId = new Map(filesToAdd.value.map((file) => [file.id, file]))
    for (const file of uploaded) byId.set(file.id, file)
    filesToAdd.value = [...byId.values()]
  }

  const setFilesToAdd = (files: Ech0File[]) => {
    filesToAdd.value = [...files]
  }

  const reorderFilesByIds = (orderedIds: string[]) => {
    if (orderedIds.length === 0) return
    const rank = new Map(orderedIds.map((id, i) => [id, i]))
    const managed = filesToAdd.value
      .filter((file) => rank.has(file.id))
      .sort((a, b) => (rank.get(a.id) ?? 0) - (rank.get(b.id) ?? 0))
    let cursor = 0
    filesToAdd.value = filesToAdd.value.map((file) =>
      rank.has(file.id) ? managed[cursor++]! : file,
    )
  }

  const removeFileAt = (index: number) => {
    filesToAdd.value = filesToAdd.value.filter((_, i) => i !== index)
  }

  const resetFilesState = () => {
    selectedCategory.value = FILE_CATEGORY.IMAGE
    filesToAdd.value = []
  }

  return {
    fileUploading,
    filesToAdd,
    selectedCategory,
    hasFile,
    mediaCategory,
    effectiveCategory,
    setSelectedCategory,
    setUploadedFiles,
    setFilesToAdd,
    reorderFilesByIds,
    removeFileAt,
    resetFilesState,
  }
}
