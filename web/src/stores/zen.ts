import type { Echo } from '@/api'
// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { listEchos } from '@/api'

export const useZenStore = defineStore('zenStore', () => {
  const normalizeId = (echo: Echo): string => String(echo?.id ?? '').trim()

  const echoList = ref<Echo[]>([])
  const isLoading = ref<boolean>(false)
  const pageSize = ref<number>(20)
  const nextPageToken = ref<string | null>(null)

  const hasMore = computed(() => {
    if (echoList.value.length === 0 && nextPageToken.value === null) return true
    return nextPageToken.value !== ''
  })

  let pendingFetch: Promise<void> | null = null

  async function loadNextPage(): Promise<void> {
    if (pendingFetch) return pendingFetch
    if (echoList.value.length > 0 && !hasMore.value) return

    isLoading.value = true
    pendingFetch = listEchos({
      pageSize: pageSize.value,
      pageToken: nextPageToken.value ?? undefined,
    })
      .then((res) => {
        const incoming = (res.items ?? []).map((item) => ({
          ...item,
          id: normalizeId(item),
        }))
        const seen = new Set(echoList.value.map((e) => e.id))
        const fresh = incoming.filter((item) => item.id && !seen.has(item.id))
        echoList.value.push(...fresh)
        nextPageToken.value = res.nextPageToken || ''
      })
      .finally(() => {
        isLoading.value = false
        pendingFetch = null
      })

    return pendingFetch
  }

  function reset(): void {
    echoList.value = []
    nextPageToken.value = null
  }

  return {
    echoList,
    isLoading,
    pageSize,
    hasMore,
    loadNextPage,
    reset,
  }
})
