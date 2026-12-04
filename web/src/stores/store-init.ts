// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { useThemeStore } from './theme'
import { useUserStore } from './user'
import { useSettingStore } from './setting'
import { useEditorStore } from './editor'

export async function initStores() {
  const themeStore = useThemeStore()
  const userStore = useUserStore()
  const settingStore = useSettingStore()
  const editorStore = useEditorStore()

  themeStore.init()
  // Session and public settings are independent requests; run them together.
  await Promise.all([
    userStore.init(),
    settingStore.init().catch((error) => console.error('Failed to load settings:', error)),
  ])
  editorStore.init()
}
