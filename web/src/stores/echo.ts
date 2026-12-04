// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import {
  createTag as createTagRequest,
  getEcho,
  listEchos,
  listTags,
  type EchoQuery,
} from '@/api'
import type { Echo, EchoVisibilityFilter, ReactionCount, Tag } from '@/api'
import { TIMELINE_BASE_PAGE_SIZE, TIMELINE_PAGE_ITEMS, timelineChunkSize } from '@/utils/timeline'

/** Backoff before each automatic retry of a failed load-more; past these the reader retries by hand. */
const MORE_RETRY_DELAYS_MS = [1000, 3000]
const PAGE_SIZE = TIMELINE_BASE_PAGE_SIZE

type LoadPhase = 'first' | 'more'

export const useEchoStore = defineStore('echoStore', () => {
  const echoList = ref<Echo[]>([])
  const echoIndexMap = ref(new Map<string, number>())
  const isLoading = ref<boolean>(true)
  const hasFetched = ref<boolean>(false)
  const isLoadingMore = ref<boolean>(false)
  const loadError = ref<LoadPhase | null>(null)
  const pageSize = ref<number>(PAGE_SIZE)

  /**
   * `undefined` = the current query has not been fetched yet, a string = the
   * next keyset position, `null` = the feed is exhausted. This single ref is
   * the only pagination state the view has to understand.
   */
  const nextCursor = ref<string | null | undefined>(undefined)
  const loadedSignature = ref<string | null>(null)
  /** Page the feed is showing (0-based), and the cursor that opens each page walked so far. */
  const pageIndex = ref<number>(0)
  const pageStarts = ref<string[]>([''])
  /** The last open request, replayed when it fails. */
  let openRequest: { target: number; size: number } | null = null
  let moreFailures = 0
  let moreRetryTimer: number | undefined
  let generation = 0

  const searchValue = ref<string>('')
  const searchingMode = computed(() => searchValue.value.length > 0)

  const tagList = ref<Tag[]>([])
  const tagOptions = computed<string[]>(() => tagList.value.map((tag) => tag.name))

  const isFilteringMode = ref<boolean>(false)
  const filteredTag = ref<Tag | null>(null)

  const dateFrom = ref<number | null>(null)
  const dateTo = ref<number | null>(null)
  const isDateRangeActive = computed(() => dateFrom.value !== null || dateTo.value !== null)

  const selectedTagIds = ref<string[]>([])
  const isTagSelectionActive = computed(() => selectedTagIds.value.length > 0)

  const visibilityFilter = ref<EchoVisibilityFilter>('all')
  const isVisibilityFilterActive = computed(() => visibilityFilter.value !== 'all')

  /** Narrows the feed to Echoes authored by the signed-in user. */
  const mineOnly = ref<boolean>(false)
  const isMineFilterActive = computed(() => mineOnly.value)

  const pageFull = computed(() => echoList.value.length >= TIMELINE_PAGE_ITEMS)

  // Auto-load stops at the page boundary; the reader then steps to the next page.
  const canLoadMore = computed(
    () =>
      nextCursor.value !== undefined &&
      nextCursor.value !== null &&
      !pageFull.value &&
      !isLoading.value &&
      !isLoadingMore.value &&
      loadError.value === null,
  )

  const hasNextPage = computed(
    () =>
      typeof nextCursor.value === 'string' &&
      pageFull.value &&
      !isLoading.value &&
      loadError.value === null,
  )

  const hasPrevPage = computed(() => pageIndex.value > 0 && !isLoading.value)

  // Once the feed has left its first page the pager stays, so the reader can
  // step back even on an empty tail page.
  const isPaged = computed(() => pageIndex.value > 0 || pageStarts.value.length > 1)

  /**
   * True whenever the timeline is showing a narrowed result set. Site-level UI
   * (onboarding) must not read the feed while this is true.
   */
  const hasActiveQuery = computed(
    () =>
      searchingMode.value ||
      isFilteringMode.value ||
      isDateRangeActive.value ||
      isTagSelectionActive.value ||
      isVisibilityFilterActive.value ||
      isMineFilterActive.value,
  )

  watch(searchingMode, (newValue, oldValue) => {
    if (newValue === false && oldValue === true) {
      refreshEchos()
    }
  })

  function buildQuery(): EchoQuery {
    const tagIds = new Set<string>()
    if (isFilteringMode.value && filteredTag.value) {
      tagIds.add(filteredTag.value.id)
    }
    selectedTagIds.value.forEach((id) => tagIds.add(id))
    return {
      search: searchValue.value || undefined,
      tagIds: tagIds.size > 0 ? Array.from(tagIds) : undefined,
      dateFrom: dateFrom.value ?? undefined,
      dateTo: dateTo.value ?? undefined,
      visibility: visibilityFilter.value,
      mine: mineOnly.value || undefined,
    }
  }

  /**
   * Identifies the filter set currently backing the loaded stream. Mounting the
   * timeline again (tab switches, back navigation) reuses the loaded pages only
   * while this still matches.
   */
  function querySignature(): string {
    const query = buildQuery()
    return JSON.stringify([
      query.search ?? '',
      [...(query.tagIds ?? [])].sort(),
      query.dateFrom ?? null,
      query.dateTo ?? null,
      visibilityFilter.value,
      mineOnly.value,
    ])
  }

  const isTimelineCurrent = computed(
    () => loadedSignature.value !== null && loadedSignature.value === querySignature(),
  )

  const resetDateRange = () => {
    dateFrom.value = null
    dateTo.value = null
  }

  const resetSelectedTags = () => {
    selectedTagIds.value = []
  }

  const resetVisibilityFilter = () => {
    visibilityFilter.value = 'all'
  }

  const resetMineFilter = () => {
    mineOnly.value = false
  }

  const removeSelectedTag = (tagId: string) => {
    selectedTagIds.value = selectedTagIds.value.filter((id) => id !== tagId)
    if (filteredTag.value?.id === tagId && isFilteringMode.value) {
      isFilteringMode.value = false
      filteredTag.value = null
    }
  }

  const rebuildIndex = () => {
    const nextIndex = new Map<string, number>()
    echoList.value.forEach((item, idx) => {
      nextIndex.set(item.id, idx)
    })
    echoIndexMap.value = nextIndex
  }

  const appendDeduped = (items: Echo[]) => {
    const seen = new Set(echoList.value.map((item) => item.id))
    items.forEach((item) => {
      if (!item.id || seen.has(item.id)) return
      seen.add(item.id)
      echoList.value.push(item)
    })
    rebuildIndex()
  }

  const clearMoreRetry = () => {
    clearTimeout(moreRetryTimer)
    moreRetryTimer = undefined
    moreFailures = 0
  }

  // A failed load-more retries on a short backoff before the reader is asked
  // to press retry. The loading state is held during the backoff, so the
  // sentinel cannot start a second request in the meantime.
  const failMore = (requestGeneration: number) => {
    if (requestGeneration !== generation) return
    const delay = MORE_RETRY_DELAYS_MS[moreFailures]
    if (delay !== undefined) {
      moreFailures += 1
      moreRetryTimer = window.setTimeout(() => {
        moreRetryTimer = undefined
        isLoadingMore.value = false
        void loadMore()
      }, delay)
      return
    }
    moreFailures = 0
    isLoadingMore.value = false
    loadError.value = 'more'
  }

  /**
   * Opens page `target` as the current page. Pages before it that were never
   * opened are walked first: a full-page request returns the cursor that opens
   * the following page, so the walk costs one request per page and keeps none
   * of the items.
   */
  async function openPage(target: number, size: number): Promise<void> {
    const requestGeneration = ++generation
    openRequest = { target, size }
    clearMoreRetry()
    isLoading.value = true
    isLoadingMore.value = false
    loadError.value = null
    loadedSignature.value = null
    nextCursor.value = undefined
    echoList.value = []
    echoIndexMap.value = new Map()

    try {
      // Describe the request with the filters it was built from, not with
      // whatever the store holds when the response lands.
      const requestSignature = querySignature()
      let index = Math.min(target, pageStarts.value.length - 1)
      let cursor = pageStarts.value[index] ?? ''
      while (index < target) {
        const walked = await listEchos({
          ...buildQuery(),
          pageSize: TIMELINE_PAGE_ITEMS,
          pageToken: cursor,
        })
        if (requestGeneration !== generation) return
        // Only a full page reports a boundary; empty means the feed ends first.
        const boundary = walked.nextPageToken
        if (!boundary) break
        index += 1
        cursor = boundary
        pageStarts.value[index] = boundary
      }

      const res = await listEchos({
        ...buildQuery(),
        pageSize: timelineChunkSize(size, 0),
        pageToken: cursor,
      })
      if (requestGeneration !== generation) return
      pageIndex.value = index
      appendDeduped(res.items)
      nextCursor.value = res.nextPageToken || null
      loadedSignature.value = requestSignature
    } catch {
      if (requestGeneration === generation) {
        loadError.value = 'first'
      }
    } finally {
      if (requestGeneration === generation) {
        isLoading.value = false
      }
    }
  }

  /** Opens a stream at page `target`, walking the cursor chain up to it when needed. */
  async function openAt(target: number, size?: number): Promise<void> {
    pageStarts.value = ['']
    hasFetched.value = true
    await openPage(target, size ?? pageSize.value)
  }

  /**
   * Reopens page `target` from a cursor chain stored on a previous visit. A
   * complete chain reaches the page in one request; a short one is walked from
   * its last entry exactly like `openAt`.
   */
  async function openFromChain(target: number, starts: string[], size?: number): Promise<void> {
    const depth = Math.max(0, Math.trunc(target))
    pageStarts.value = starts.length > 0 && starts[0] === '' ? [...starts] : ['']
    hasFetched.value = true
    await openPage(depth, size ?? pageSize.value)
  }

  /** Reopens the feed from the top; `initialPageSize` sizes the first chunk. */
  async function refreshEchos(initialPageSize?: number): Promise<void> {
    await openAt(0, initialPageSize)
  }

  /** Appends the next chunk of the current page; never crosses the page boundary. */
  async function loadMore(): Promise<void> {
    const cursor = nextCursor.value
    if (!cursor || isLoading.value || isLoadingMore.value || loadError.value !== null) return
    if (!isTimelineCurrent.value) {
      await refreshEchos()
      return
    }
    const chunk = timelineChunkSize(pageSize.value, echoList.value.length)
    if (chunk <= 0) return

    const requestGeneration = generation
    isLoadingMore.value = true
    try {
      const res = await listEchos({
        ...buildQuery(),
        pageSize: chunk,
        pageToken: cursor,
      })
      if (requestGeneration !== generation) return
      moreFailures = 0
      appendDeduped(res.items)
      nextCursor.value = res.nextPageToken || null
    } catch {
      failMore(requestGeneration)
    } finally {
      if (requestGeneration === generation && moreRetryTimer === undefined) {
        isLoadingMore.value = false
      }
    }
  }

  /** Steps to the page after the full one; its opening cursor is the boundary just reached. */
  async function nextPage(): Promise<void> {
    const boundary = nextCursor.value
    if (!hasNextPage.value || typeof boundary !== 'string') return
    pageStarts.value = [...pageStarts.value.slice(0, pageIndex.value + 1), boundary]
    await openPage(pageIndex.value + 1, pageSize.value)
  }

  /** Steps back one page; its opening cursor was recorded when the feed walked past it. */
  async function prevPage(): Promise<void> {
    if (!hasPrevPage.value) return
    await openPage(pageIndex.value - 1, pageSize.value)
  }

  const retryLoad = async (): Promise<void> => {
    const phase = loadError.value
    if (phase === null) return
    loadError.value = null
    if (phase === 'first') {
      // Re-open exactly the request that failed, at the depth it asked for.
      if (openRequest) await openPage(openRequest.target, openRequest.size)
      return
    }
    moreFailures = 0
    await loadMore()
  }

  const clearEchos = () => {
    generation++
    clearMoreRetry()
    nextCursor.value = undefined
    loadedSignature.value = null
    openRequest = null
    pageIndex.value = 0
    pageStarts.value = ['']
    loadError.value = null
    echoList.value = []
    echoIndexMap.value = new Map()
    isLoading.value = false
    isLoadingMore.value = false
    hasFetched.value = false
  }

  const replaceEcho = (echo: Echo) => {
    const idx = echoIndexMap.value.get(echo.id)
    if (idx === undefined) return
    echoList.value[idx] = echo
    rebuildIndex()
  }

  const removeEcho = (echoId: string) => {
    const idx = echoIndexMap.value.get(echoId)
    if (idx === undefined) return
    echoList.value.splice(idx, 1)
    rebuildIndex()
  }

  const setEchoReactions = (echoId: string, reactions: ReactionCount[]) => {
    const idx = echoIndexMap.value.get(echoId)
    if (idx === undefined) return
    const targetEcho = echoList.value[idx]
    if (!targetEcho) return
    echoList.value[idx] = { ...targetEcho, reactions }
  }

  const pendingEchoMap = new Map<string, Promise<Echo | null>>()

  const prefetchEcho = (echoId: string): Promise<Echo | null> => {
    const id = String(echoId ?? '').trim()
    if (!id) return Promise.resolve(null)

    const idx = echoIndexMap.value.get(id)
    if (idx !== undefined && echoList.value[idx]) {
      return Promise.resolve(echoList.value[idx]!)
    }

    const existing = pendingEchoMap.get(id)
    if (existing) return existing

    const promise: Promise<Echo | null> = getEcho(id)
      .catch(() => null)
      .finally(() => {
        pendingEchoMap.delete(id)
      })

    pendingEchoMap.set(id, promise)
    return promise
  }

  const getTags = async () => {
    const res = await listTags()
    tagList.value.splice(0, tagList.value.length, ...res.items)
  }

  const createTag = async (name: string) => {
    const tag = await createTagRequest(name)
    await getTags()
    return tag
  }

  let tagsLoadPromise: Promise<void> | null = null
  const ensureTagsLoaded = (): Promise<void> => {
    if (tagList.value.length > 0) return Promise.resolve()
    if (tagsLoadPromise) return tagsLoadPromise
    tagsLoadPromise = getTags().finally(() => {
      tagsLoadPromise = null
    })
    return tagsLoadPromise
  }

  return {
    echoList,
    echoIndexMap,
    isLoading,
    hasFetched,
    isLoadingMore,
    loadError,
    pageSize,
    nextCursor,
    canLoadMore,
    pageIndex,
    pageStarts,
    querySignature,
    hasNextPage,
    hasPrevPage,
    isPaged,
    isTimelineCurrent,
    loadedSignature,
    searchValue,
    searchingMode,
    tagList,
    tagOptions,

    isFilteringMode,
    filteredTag,

    dateFrom,
    dateTo,
    isDateRangeActive,

    selectedTagIds,
    isTagSelectionActive,

    visibilityFilter,
    isVisibilityFilterActive,

    mineOnly,
    isMineFilterActive,
    hasActiveQuery,

    openAt,
    openFromChain,
    refreshEchos,
    loadMore,
    nextPage,
    prevPage,
    retryLoad,
    clearEchos,
    resetDateRange,
    resetSelectedTags,
    resetVisibilityFilter,
    resetMineFilter,
    removeSelectedTag,
    replaceEcho,
    removeEcho,
    setEchoReactions,
    prefetchEcho,
    getTags,
    ensureTagsLoaded,
    createTag,
  }
})
