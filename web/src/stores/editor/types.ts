// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import type { Echo, Ech0File, Visibility } from '@/api'

export type LocationToAdd = {
  latitude: number | null
  longitude: number | null
  placeholder: string
}

export type ExtensionToAdd = {
  extension: string
  extension_type: string
}

export type WebsiteToAdd = {
  title: string
  site: string
}

export type TweetToAdd = {
  url: string
  username: string
  statusId: string
}

export type EditorEchoDraft = {
  content: string
  visibility: Visibility
  layout: string
}

export type EditorSession = { kind: 'compose' } | { kind: 'update'; echo: Echo }

export type EditorDraft = {
  savedAt: number
  echoToAdd: EditorEchoDraft
  filesToAdd: Ech0File[]
  websiteToAdd: WebsiteToAdd
  videoURL: string
  musicURL: string
  githubRepo: string
  extensionToAdd: ExtensionToAdd
  locationToAdd: LocationToAdd
  tweetToAdd: TweetToAdd
  tagToAdd: string[]
}

export type Translate = (key: string, params?: Record<string, unknown>) => string
