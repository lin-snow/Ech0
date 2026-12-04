// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useSettingStore } from '@/stores/setting'

const apiMocks = vi.hoisted(() => ({
  getPublicSettings: vi.fn(),
}))

vi.mock('@/api', () => apiMocks)

describe('settingStore.init', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('loads the public settings exactly once', async () => {
    apiMocks.getPublicSettings.mockResolvedValue({
      siteTitle: 'Ech0',
      serverName: 'Ech0',
      serverUrl: '',
      allowRegister: true,
      locale: 'zh-CN',
    })

    const settingStore = useSettingStore()
    await settingStore.init()

    expect(apiMocks.getPublicSettings).toHaveBeenCalledTimes(1)
    expect(settingStore.SystemSetting.siteTitle).toBe('Ech0')
  })

  it('keeps the defaults when the request fails', async () => {
    apiMocks.getPublicSettings.mockRejectedValue(new Error('offline'))

    const settingStore = useSettingStore()
    await settingStore.init()

    expect(settingStore.SystemSetting.siteTitle).toBe('Ech0')
  })
})
