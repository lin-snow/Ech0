// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

export const FILE_CATEGORY = {
  IMAGE: 'image',
  AUDIO: 'audio',
  VIDEO: 'video',
  DOCUMENT: 'document',
  FILE: 'file',
} as const

export type FileCategory = (typeof FILE_CATEGORY)[keyof typeof FILE_CATEGORY]

export const FILE_CATEGORY_VALUES = Object.values(FILE_CATEGORY) as FileCategory[]
