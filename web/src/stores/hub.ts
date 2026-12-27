// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  CONNECT_PROTOCOL_LEGACY,
  fetchPeerEchoesPage,
  fetchPeerProfile,
  normalizeBaseUrl,
} from '@/utils/connectPeer'
import { useConnectStore } from './connect'
import { i18n } from '@/locales'

type HubEmptyReason = 'no-connects' | 'no-instances' | 'no-echos'

interface HubState {
  url: string
  protocol: string
  buffer: App.Api.Hub.Echo[]
  currentPage: number
  nextPageToken: string
  hasMore: boolean
  isLoading: boolean
}

export const useHubStore = defineStore('hubStore', () => {
  const connectStore = useConnectStore()

  const hubList = ref<App.Api.Hub.HubList>([])
  const hubinfoList = ref<App.Api.Hub.HubInfoList>([])
  const hubInfoMap = ref<Map<string, App.Api.Hub.HubItemInfo>>(new Map())
  const hubStates = ref<Map<string, HubState>>(new Map())

  const echoList = ref<App.Api.Hub.Echo[]>([])
  const existingIds = ref<Set<string>>(new Set())

  const isPreparing = ref<boolean>(true)
  const isLoading = ref<boolean>(false)
  const hasTriedInitialLoad = ref<boolean>(false)
  const pageSize = ref<number>(10)
  const batchSize = ref<number>(10)
  const hasMore = ref<boolean>(true)
  const emptyReason = ref<HubEmptyReason | null>(null)
  let generation = 0

  const getHubList = async () => {
    generation += 1
    const currentGeneration = generation
    isPreparing.value = true
    hasTriedInitialLoad.value = false
    emptyReason.value = null
    echoList.value = []
    existingIds.value = new Set()
    hubInfoMap.value = new Map()
    hubinfoList.value = []
    hubStates.value = new Map()
    hasMore.value = true

    await connectStore.getConnect({ force: true })
    if (currentGeneration !== generation) return

    hubList.value = [...connectStore.connects]
    if (hubList.value.length === 0) {
      emptyReason.value = 'no-connects'
    }
  }

  const getHubInfoList = async () => {
    const currentGeneration = generation
    if (hubList.value.length === 0) {
      emptyReason.value = 'no-connects'
      isPreparing.value = false
      return
    }

    hubList.value = hubList.value.map((item) => {
      return typeof item === 'string'
        ? normalizeBaseUrl(item)
        : {
            ...item,
            connect_url: normalizeBaseUrl(item.connect_url),
          }
    })

    const promises = hubList.value.map(async (hub) => {
      const url = typeof hub === 'string' ? hub : hub.connect_url
      const knownProtocol = typeof hub === 'string' ? undefined : hub.protocol
      return await fetchPeerProfile(url, { knownProtocol, timeoutMs: 5000 })
    })

    const results = await Promise.allSettled(promises)
    if (currentGeneration !== generation) return

    const validHubs: typeof hubList.value = []
    const failedHubs: string[] = []

    results.forEach((result, index) => {
      const hub = hubList.value[index]
      if (!hub) return

      const hubUrl = typeof hub === 'string' ? hub : hub.connect_url

      if (result.status === 'fulfilled' && result.value) {
        hubinfoList.value.push(result.value)
        validHubs.push(hub)
        hubInfoMap.value.set(hubUrl, result.value)
      } else {
        failedHubs.push(hubUrl)
        console.warn(`[Hub] 实例不可用，已排除: ${hubUrl}`)
      }
    })

    hubList.value = validHubs

    if (hubList.value.length === 0) {
      emptyReason.value = 'no-instances'
      isPreparing.value = false
      return
    }

    hubStates.value.clear()
    for (const hub of hubList.value) {
      const url = typeof hub === 'string' ? hub : hub.connect_url
      const info = hubInfoMap.value.get(url)
      hubStates.value.set(url, {
        url,
        protocol: info?.protocol || CONNECT_PROTOCOL_LEGACY,
        buffer: [],
        currentPage: 1,
        nextPageToken: '',
        hasMore: true,
        isLoading: false,
      })
    }

    isPreparing.value = false
    console.info(String(i18n.global.t('hub.connectedCount', { count: hubList.value.length })))

    await Promise.all(Array.from(hubStates.value.keys()).map((url) => fetchHubPage(url)))
  }

  const fetchHubPage = async (hubUrl: string): Promise<void> => {
    const state = hubStates.value.get(hubUrl)
    if (!state || state.isLoading || !state.hasMore) return

    state.isLoading = true
    try {
      const page = await fetchPeerEchoesPage({
        baseUrl: hubUrl,
        protocol: state.protocol,
        page: state.currentPage,
        pageSize: pageSize.value,
        pageToken: state.nextPageToken,
        info: hubInfoMap.value.get(hubUrl),
      })

      state.buffer.push(...page.items)
      state.currentPage++
      state.nextPageToken = page.nextPageToken
      state.hasMore = page.hasMore
    } catch (err) {
      console.error(`[Hub] 请求异常: ${hubUrl}`, err)
      state.hasMore = false
    } finally {
      state.isLoading = false
    }
  }

  const loadEchoListPage = async () => {
    if (isLoading.value || isPreparing.value) return
    const currentGeneration = generation

    const canLoadMore = Array.from(hubStates.value.values()).some(
      (s) => s.hasMore || s.buffer.length > 0,
    )
    if (!canLoadMore) {
      hasMore.value = false
      hasTriedInitialLoad.value = true
      if (echoList.value.length === 0 && emptyReason.value === null) {
        emptyReason.value = 'no-echos'
      }
      return
    }

    isLoading.value = true
    try {
      const result: App.Api.Hub.Echo[] = []
      let attempts = 0
      const maxAttempts = batchSize.value * 3

      while (result.length < batchSize.value && attempts < maxAttempts) {
        attempts++

        let maxTs = -1
        let maxHubUrl: string | null = null

        for (const [url, state] of hubStates.value) {
          const head = state.buffer[0]
          if (head) {
            const headTs = head.createdTs
            if (headTs > maxTs) {
              maxTs = headTs
              maxHubUrl = url
            }
          }
        }

        if (maxHubUrl === null) {
          const emptyHubsWithMore = Array.from(hubStates.value.values()).filter(
            (s) => s.hasMore && !s.isLoading && s.buffer.length === 0,
          )

          if (emptyHubsWithMore.length === 0) {
            break
          }

          await Promise.all(emptyHubsWithMore.map((s) => fetchHubPage(s.url)))
          if (currentGeneration !== generation) return
          continue
        }

        const state = hubStates.value.get(maxHubUrl)!
        const echo = state.buffer.shift()!

        const key = `${echo.server_url}-${echo.id}`
        if (!existingIds.value.has(key)) {
          existingIds.value.add(key)
          result.push(echo)
        }

        if (state.buffer.length < 3 && state.hasMore && !state.isLoading) {
          fetchHubPage(maxHubUrl)
        }
      }

      if (currentGeneration !== generation) return

      echoList.value.push(...result)

      hasMore.value = Array.from(hubStates.value.values()).some(
        (s) => s.hasMore || s.buffer.length > 0,
      )
    } finally {
      isLoading.value = false
      if (currentGeneration === generation) {
        hasTriedInitialLoad.value = true
        if (echoList.value.length === 0 && emptyReason.value === null) {
          emptyReason.value = 'no-echos'
        }
      }
    }
  }

  return {
    echoList,
    hubList,
    hubInfoMap,
    hubinfoList,
    hubStates,
    isLoading,
    isPreparing,
    hasTriedInitialLoad,
    emptyReason,
    pageSize,
    batchSize,
    hasMore,
    getHubList,
    getHubInfoList,
    loadEchoListPage,
  }
})
