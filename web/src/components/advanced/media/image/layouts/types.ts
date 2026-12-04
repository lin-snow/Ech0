import type { EchoFileView } from '@/utils/echo'
// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

export type GalleryOpenHandler = (startIndex: number, sourceElement?: HTMLElement | null) => void

export type GalleryImageHelperProps = {
  images: EchoFileView[]
  resolvedSrcs: string[]
  getAlt: (idx: number) => string
  isLoaded: (image: EchoFileView, idx: number) => boolean
  markLoaded: (image: EchoFileView, idx: number) => void
  open: GalleryOpenHandler
  priority?: boolean
}

export type GalleryWithImageKeyProps = GalleryImageHelperProps & {
  getImageKey: (image: EchoFileView, idx: number) => string
}

export type GalleryWithAspectRatioProps = GalleryImageHelperProps & {
  getAspectRatioStyle: (
    image: EchoFileView,
    loaded: boolean,
  ) => Record<string, string> | undefined
}

export type GalleryHorizontalProps = GalleryWithImageKeyProps & {
  getHorizontalAspectStyle: (
    image: EchoFileView,
    loaded: boolean,
  ) => Record<string, string> | undefined
}

export type GalleryStackProps = GalleryWithImageKeyProps

export type GalleryWaterfallProps = GalleryWithImageKeyProps & {
  getAspectRatioStyle: (
    image: EchoFileView,
    loaded: boolean,
  ) => Record<string, string> | undefined
}
