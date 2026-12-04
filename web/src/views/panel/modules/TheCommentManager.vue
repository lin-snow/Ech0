<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="flex flex-row items-center justify-between mb-3">
      <div>
        <h1 class="text-[var(--color-text-primary)] font-bold text-lg">
          {{ t('commentManager.listTitle') }}
        </h1>
        <p class="text-sm text-[var(--color-text-muted)]">
          {{ t('commentManager.listSubtitle') }}
        </p>
      </div>
      <BaseButton class="h-8 rounded-md px-3 text-xs" :loading="loading" @click="reload">
        {{ t('commonUi.refresh') }}
      </BaseButton>
    </div>

    <div class="flex flex-wrap items-center gap-2 mb-3">
      <BaseSelect v-model="filters.status" :options="statusOptions" class="w-40" />
      <BaseSelect v-model="filters.hot" :options="hotOptions" class="w-36" />
      <BaseInput
        v-model.trim="filters.search"
        class="w-56"
        :placeholder="t('commentManager.searchPlaceholder')"
        @keyup.enter="reload"
      />
      <BaseButton class="h-8 rounded-md px-3 text-xs" :loading="loading" @click="reload">
        {{ t('commentManager.query') }}
      </BaseButton>
    </div>

    <div v-if="selectedIds.length" class="flex flex-wrap items-center gap-2 mb-2">
      <span class="text-xs text-[var(--color-text-muted)]">
        {{ t('commentManager.total', { total: selectedIds.length }) }}
      </span>
      <BaseButton class="h-7 rounded-md px-2 text-xs" @click="batch('approve')">
        {{ t('commentManager.batchApprove') }}
      </BaseButton>
      <BaseButton class="h-7 rounded-md px-2 text-xs" @click="batch('reject')">
        {{ t('commentManager.batchReject') }}
      </BaseButton>
      <BaseButton class="h-7 rounded-md px-2 text-xs" @click="batch('delete')">
        {{ t('commentManager.batchDelete') }}
      </BaseButton>
    </div>

    <TheLoadingIndicator v-if="loading" :label="t('commentSection.loading')" />

    <div v-else-if="items.length === 0" class="flex justify-center py-6 text-sm text-[var(--color-text-muted)]">
      {{ t('commentManager.empty') }}
    </div>

    <template v-else>
      <div class="overflow-x-auto border border-[var(--color-border-subtle)] rounded-lg">
        <table class="w-full min-w-[820px] table-fixed text-sm">
          <thead>
            <tr class="bg-[var(--color-bg-muted)]/70 text-left text-[var(--color-text-muted)]">
              <th class="w-9 px-2 py-2">
                <input
                  type="checkbox"
                  :checked="allSelected"
                  :aria-label="t('commentManager.selectFirst')"
                  @change="toggleAll"
                />
              </th>
              <th class="w-36 px-2 py-2 whitespace-nowrap">{{ t('commentManager.nickname') }}</th>
              <th class="px-2 py-2">{{ t('commentSection.commentPlaceholder') }}</th>
              <th class="w-28 px-2 py-2 whitespace-nowrap">{{ t('commentManager.statusAll') }}</th>
              <th class="w-20 px-2 py-2 whitespace-nowrap">{{ t('commentManager.hotColumn') }}</th>
              <th class="w-28 px-2 py-2 whitespace-nowrap">{{ t('commentManager.time') }}</th>
              <th class="w-44 px-2 py-2 text-right whitespace-nowrap">
                {{ t('commonUi.actions') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="entry in items"
              :key="entry.comment.id"
              class="border-t border-[var(--color-border-subtle)] align-top text-[var(--color-text-secondary)]"
            >
              <td class="px-2 py-2">
                <input
                  type="checkbox"
                  :checked="selectedIds.includes(entry.comment.id)"
                  :aria-label="t('commentManager.selectFirst')"
                  @change="toggleOne(entry.comment.id)"
                />
              </td>
              <td class="px-2 py-2">
                <div class="font-semibold text-[var(--color-text-primary)] truncate">
                  {{ entry.comment.authorName }}
                </div>
                <div class="text-xs text-[var(--color-text-muted)] truncate">
                  {{ entry.authorEmail || '—' }}
                </div>
                <div class="text-xs text-[var(--color-text-muted)]">
                  {{ entry.comment.source === 'member' ? t('commentManager.source') : '' }}
                  <span v-if="entry.comment.source === 'member'">
                    {{ t('commentSection.verifiedUser') }}
                  </span>
                </div>
              </td>
              <td class="px-2 py-2">
                <button type="button" class="text-left" @click="toggleExpand(entry.comment.id)">
                  <p :class="expandedId === entry.comment.id ? '' : 'line-clamp-2'">
                    {{ entry.comment.content }}
                  </p>
                </button>
                <RouterLink
                  v-if="entry.comment.echoId"
                  :to="`/echo/${entry.comment.echoId}`"
                  class="text-xs text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)]"
                >
                  #{{ entry.comment.echoId.slice(0, 8) }}
                </RouterLink>
              </td>
              <td class="px-2 py-2">
                <span class="text-xs">{{ statusLabel(entry.status) }}</span>
              </td>
              <td class="px-2 py-2 text-xs">
                <BaseSwitch
                  :model-value="entry.comment.hot"
                  :disabled="entry.status !== 'approved' || busyId === entry.comment.id"
                  :title="entry.comment.hot ? t('commentManager.hotUnset') : t('commentManager.hotSet')"
                  @update:model-value="(hot) => toggleHot(entry, hot)"
                />
              </td>
              <td class="px-2 py-2 text-xs text-[var(--color-text-muted)] whitespace-nowrap">
                {{ formatDate(entry.comment.createdAt) }}
              </td>
              <td class="px-2 py-2">
                <div class="flex items-center justify-end gap-1">
                  <BaseButton
                    v-if="entry.status !== 'approved'"
                    class="h-7 rounded-md px-2 text-xs"
                    :disabled="busyId === entry.comment.id"
                    @click="setStatus(entry, 'approved')"
                  >
                    {{ t('commentManager.approve') }}
                  </BaseButton>
                  <BaseButton
                    v-if="entry.status !== 'rejected'"
                    class="h-7 rounded-md px-2 text-xs"
                    :disabled="busyId === entry.comment.id"
                    @click="setStatus(entry, 'rejected')"
                  >
                    {{ t('commentManager.reject') }}
                  </BaseButton>
                  <BaseButton
                    class="h-7 rounded-md px-2 text-xs"
                    :disabled="busyId === entry.comment.id"
                    @click="remove(entry)"
                  >
                    {{ t('commentManager.delete') }}
                  </BaseButton>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="flex items-center justify-end gap-2 mt-3">
        <BaseButton class="h-8 rounded-md px-3 text-xs" :disabled="!canPrev" @click="prevPage">
          {{ t('commentManager.prevPage') }}
        </BaseButton>
        <BaseButton class="h-8 rounded-md px-3 text-xs" :disabled="!nextPageToken" @click="nextPage">
          {{ t('commentManager.nextPage') }}
        </BaseButton>
      </div>
    </template>
  </PanelCard>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ApiError,
  batchUpdateComments,
  deleteComment,
  listAdminComments,
  updateCommentHot,
  updateCommentStatus,
  type AdminComment,
  type BatchCommentAction,
  type CommentStatus,
} from '@/api'
import { theToast } from '@/utils/toast'
import { formatDate } from '@/utils/other'
import PanelCard from '@/layout/PanelCard.vue'
import BaseButton from '@/components/common/BaseButton.vue'
import BaseInput from '@/components/common/BaseInput.vue'
import BaseSelect from '@/components/common/BaseSelect.vue'
import BaseSwitch from '@/components/common/BaseSwitch.vue'
import TheLoadingIndicator from '@/components/common/TheLoadingIndicator.vue'

const { t } = useI18n()

const items = ref<AdminComment[]>([])
const loading = ref(false)
const busyId = ref('')
const expandedId = ref('')
const selectedIds = ref<string[]>([])
const nextPageToken = ref('')
const pageTokens = ref<string[]>([])

const filters = reactive({
  status: '' as '' | CommentStatus,
  hot: '' as '' | 'true' | 'false',
  search: '',
})

const statusOptions = computed(() => [
  { label: String(t('commentManager.statusAll')), value: '' },
  { label: String(t('commentManager.statusPending')), value: 'pending' },
  { label: String(t('commentManager.statusApproved')), value: 'approved' },
  { label: String(t('commentManager.statusRejected')), value: 'rejected' },
])

const hotOptions = computed(() => [
  { label: String(t('commentManager.hotAll')), value: '' },
  { label: String(t('commentManager.hotOnly')), value: 'true' },
  { label: String(t('commentManager.hotOnlyNot')), value: 'false' },
])

const allSelected = computed(
  () => items.value.length > 0 && items.value.every((i) => selectedIds.value.includes(i.comment.id)),
)
const canPrev = computed(() => pageTokens.value.length > 0)

const statusLabel = (status: string) =>
  status === 'pending'
    ? t('commentManager.statusPending')
    : status === 'rejected'
      ? t('commentManager.statusRejected')
      : t('commentManager.statusApproved')

const load = async (pageToken = '') => {
  loading.value = true
  try {
    const result = await listAdminComments({
      pageSize: 50,
      pageToken,
      status: filters.status,
      search: filters.search,
      hot: filters.hot === '' ? undefined : filters.hot === 'true',
    })
    items.value = result.items
    nextPageToken.value = result.nextPageToken
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 403) {
      theToast.error(error instanceof ApiError && error.message ? error.message : String(t('common.requestFailed')))
    }
  } finally {
    loading.value = false
  }
}

const reload = () => {
  pageTokens.value = []
  selectedIds.value = []
  void load()
}

const nextPage = () => {
  if (!nextPageToken.value) return
  pageTokens.value.push(nextPageToken.value)
  selectedIds.value = []
  void load(nextPageToken.value)
}

const prevPage = () => {
  pageTokens.value.pop()
  selectedIds.value = []
  void load(pageTokens.value.at(-1) ?? '')
}

const toggleAll = () => {
  selectedIds.value = allSelected.value ? [] : items.value.map((i) => i.comment.id)
}

const toggleOne = (id: string) => {
  selectedIds.value = selectedIds.value.includes(id)
    ? selectedIds.value.filter((v) => v !== id)
    : [...selectedIds.value, id]
}

const toggleExpand = (id: string) => {
  expandedId.value = expandedId.value === id ? '' : id
}

const setStatus = async (entry: AdminComment, status: CommentStatus) => {
  busyId.value = entry.comment.id
  try {
    const updated = await updateCommentStatus(
      entry.comment.id,
      status,
      entry.comment.version,
    )
    entry.status = updated.status
    entry.comment.version = updated.comment.version
  } catch (error) {
    theToast.error(error instanceof ApiError && error.message ? error.message : String(t('common.requestFailed')))
  } finally {
    busyId.value = ''
  }
}

const toggleHot = async (entry: AdminComment, hot: boolean) => {
  busyId.value = entry.comment.id
  try {
    const updated = await updateCommentHot(entry.comment.id, hot, entry.comment.version)
    entry.comment.hot = updated.hot
    entry.comment.version = updated.version
  } catch (error) {
    theToast.error(error instanceof ApiError && error.message ? error.message : String(t('common.requestFailed')))
  } finally {
    busyId.value = ''
  }
}

const remove = async (entry: AdminComment) => {
  busyId.value = entry.comment.id
  try {
    await deleteComment(entry.comment.id)
    items.value = items.value.filter((i) => i.comment.id !== entry.comment.id)
    selectedIds.value = selectedIds.value.filter((id) => id !== entry.comment.id)
  } catch (error) {
    theToast.error(error instanceof ApiError && error.message ? error.message : String(t('common.requestFailed')))
  } finally {
    busyId.value = ''
  }
}

const batch = async (action: BatchCommentAction) => {
  if (!selectedIds.value.length) {
    theToast.error(String(t('commentManager.selectFirst')))
    return
  }
  try {
    await batchUpdateComments(action, selectedIds.value)
    theToast.success(String(t('commentManager.batchSuccess')))
    reload()
  } catch (error) {
    theToast.error(error instanceof ApiError && error.message ? error.message : String(t('common.requestFailed')))
  }
}

onMounted(() => {
  void load()
})
</script>
