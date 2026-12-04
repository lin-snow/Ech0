// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getPublicSettings } from '@/api'
import type { PublicSettings } from '@/api'

const DEFAULT_SETTINGS: PublicSettings = {
  siteTitle: 'Ech0',
  serverName: 'Ech0',
  serverUrl: '',
  logoFileId: '',
  allowRegister: true,
  locale: 'zh-CN',
  icp: '',
  footer: '',
  metingApi: '',
  customCss: '',
  customJs: '',
  privacyPolicy: '',
  showPrivacyFooter: false,
  enableAgentDiscovery: true,
}

export const useSettingStore = defineStore('settingStore', () => {
  const SystemSetting = ref<PublicSettings>({ ...DEFAULT_SETTINGS })
  const loading = ref<boolean>(true)

  /** Loads the anonymous site configuration. Safe before login. */
  const init = async () => {
    try {
      SystemSetting.value = await getPublicSettings()
    } catch {
      // Keep the defaults: a failed bootstrap must not block the app mount.
    } finally {
      loading.value = false
    }
  }

  return {
    SystemSetting,
    loading,
    init,
  }
})
