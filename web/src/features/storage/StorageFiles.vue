<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <div>
        <h1 class="text-lg font-bold text-[var(--color-text-primary)]">
          {{ t('storageFileList.title') }}
        </h1>
        <p class="text-sm text-[var(--color-text-muted)]">{{ t('storageFileList.description') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <BaseInput
          v-model.trim="search"
          class="w-52"
          :placeholder="t('storageFileList.searchPlaceholder')"
          @keyup.enter="reload"
        />
        <BaseButton class="h-8 rounded-md px-3 text-xs" :loading="loading" @click="reload">
          {{ t('commonUi.refresh') }}
        </BaseButton>
      </div>
    </div>

    <div class="mb-3 rounded-lg border border-[var(--color-border-subtle)] p-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-semibold text-[var(--color-text-primary)]">
            {{ t('storageFileList.linkTitle') }}
          </h2>
          <p class="text-xs text-[var(--color-text-muted)]">
            {{ t('storageFileList.linkDescription') }}
          </p>
        </div>
        <BaseButton
          class="h-8 rounded-md px-3 text-xs"
          @click="linkOpen = !linkOpen"
        >
          {{ t('storageFileList.linkAdd') }}
        </BaseButton>
      </div>
      <div
        v-if="linkOpen"
        class="mt-3 flex flex-wrap items-center gap-2 border-t border-[var(--color-border-subtle)] pt-3"
      >
        <BaseInput
          v-model.trim="linkUrl"
          class="min-w-64 flex-1"
          :placeholder="t('storageFileList.linkUrlPlaceholder')"
        />
        <BaseInput
          v-model.trim="linkName"
          class="w-44"
          :placeholder="t('storageFileList.linkNamePlaceholder')"
        />
        <BaseButton
          class="h-8 rounded-md px-3 text-xs"
          :loading="creatingLink"
          :disabled="!linkUrl"
          @click="addLink"
        >
          {{ t('storageFileList.linkCreate') }}
        </BaseButton>
      </div>
    </div>

    <TheLoadingIndicator v-if="loading" size="sm" />

    <p
      v-else-if="files.length === 0"
      class="py-6 text-center text-sm text-[var(--color-text-muted)]"
    >
      {{ t('storageFileList.empty') }}
    </p>

    <template v-else>
      <div class="overflow-x-auto rounded-lg border border-[var(--color-border-subtle)]">
        <table class="w-full min-w-[720px] table-fixed text-sm">
          <thead>
            <tr class="bg-[var(--color-bg-muted)]/70 text-left text-[var(--color-text-muted)]">
              <th class="px-2 py-2">{{ t('storageFileList.name') }}</th>
              <th class="w-36 whitespace-nowrap px-2 py-2">{{ t('storageFileList.type') }}</th>
              <th class="w-24 whitespace-nowrap px-2 py-2">{{ t('storageFileList.size') }}</th>
              <th class="w-32 whitespace-nowrap px-2 py-2">{{ t('storageFileList.createdAt') }}</th>
              <th class="w-40 whitespace-nowrap px-2 py-2 text-right">
                {{ t('commonUi.actions') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="file in files"
              :key="file.id"
              class="border-t border-[var(--color-border-subtle)] text-[var(--color-text-secondary)]"
            >
              <td class="px-2 py-2">
                <BaseInput
                  v-if="renamingId === file.id"
                  v-model.trim="renameValue"
                  class="py-1!"
                  @keyup.enter="saveRename(file.id)"
                  @keyup.esc="cancelRename"
                />
                <span
                  v-else
                  class="block truncate text-[var(--color-text-primary)]"
                  :title="file.name"
                >
                  {{ file.name }}
                </span>
              </td>
              <td class="truncate px-2 py-2 text-xs text-[var(--color-text-muted)]">
                {{ file.contentType || '—' }}
              </td>
              <td class="px-2 py-2 text-xs tabular-nums">{{ formatSize(file.size) }}</td>
              <td class="whitespace-nowrap px-2 py-2 text-xs">{{ formatDate(file.createdAt) }}</td>
              <td class="px-2 py-2">
                <div class="flex items-center justify-end gap-1">
                  <a
                    :href="file.kind === 'linked' ? file.url : fileContentURL(file.id)"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="inline-flex h-7 items-center rounded-md px-2 text-xs font-semibold text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]"
                  >
                    {{ t('storageFileList.open') }}
                  </a>
                  <BaseButton
                    v-if="renamingId !== file.id"
                    class="h-7 rounded-md px-2 text-xs"
                    @click="startRename(file)"
                  >
                    {{ t('storageFileList.rename') }}
                  </BaseButton>
                  <BaseButton
                    v-if="renamingId === file.id"
                    class="h-7 rounded-md px-2 text-xs"
                    @click="saveRename(file.id)"
                  >
                    {{ t('commonUi.save') }}
                  </BaseButton>
                  <BaseButton
                    class="h-7 rounded-md px-2 text-xs"
                    :disabled="busyId === file.id"
                    @click="remove(file.id)"
                  >
                    {{ t('commonUi.delete') }}
                  </BaseButton>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="mt-3 flex items-center justify-end gap-2">
        <BaseButton
          class="h-8 rounded-md px-3 text-xs"
          :disabled="pageTokens.length === 0"
          @click="prevPage"
        >
          {{ t('commentManager.prevPage') }}
        </BaseButton>
        <BaseButton
          class="h-8 rounded-md px-3 text-xs"
          :disabled="!nextPageToken"
          @click="nextPage"
        >
          {{ t('commentManager.nextPage') }}
        </BaseButton>
      </div>
    </template>
  </PanelCard>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ApiError,
  createLink,
  deleteFile,
  fileContentURL,
  listFiles,
  renameFile,
  type StoredFile,
} from '@/api'
import { theToast } from '@/utils/toast'
import { formatDate } from '@/utils/other'
import PanelCard from '@/layout/PanelCard.vue'
import BaseButton from '@/components/common/BaseButton.vue'
import BaseInput from '@/components/common/BaseInput.vue'
import TheLoadingIndicator from '@/components/common/TheLoadingIndicator.vue'

const { t } = useI18n()
const files = ref<StoredFile[]>([])
const loading = ref(false)
const search = ref('')
const nextPageToken = ref('')
const pageTokens = ref<string[]>([])
const renamingId = ref('')
const renameValue = ref('')
const busyId = ref('')
const linkOpen = ref(false)
const linkUrl = ref('')
const linkName = ref('')
const creatingLink = ref(false)
const currentToken = computed(() => pageTokens.value.at(-1) ?? '')

const formatSize = (raw: string) => {
  const size = Number(raw)
  if (!Number.isFinite(size) || size < 0) return '—'
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${(size / 1024 / 1024).toFixed(1)} MB`
}

const load = async (pageToken = '') => {
  loading.value = true
  try {
    const result = await listFiles({ pageSize: 50, pageToken, search: search.value })
    files.value = result.items
    nextPageToken.value = result.nextPageToken
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 403) {
      theToast.error(
        error instanceof ApiError && error.message
          ? error.message
          : String(t('common.requestFailed')),
      )
    }
  } finally {
    loading.value = false
  }
}

const reload = () => {
  pageTokens.value = []
  void load()
}
const nextPage = () => {
  if (!nextPageToken.value) return
  pageTokens.value.push(nextPageToken.value)
  void load(nextPageToken.value)
}
const prevPage = () => {
  pageTokens.value.pop()
  void load(currentToken.value)
}
const startRename = (file: StoredFile) => {
  renamingId.value = file.id
  renameValue.value = file.name
}
const cancelRename = () => {
  renamingId.value = ''
  renameValue.value = ''
}
const saveRename = async (id: string) => {
  if (!renameValue.value) return
  try {
    const updated = await renameFile(id, renameValue.value)
    const index = files.value.findIndex((file) => file.id === id)
    if (index >= 0) files.value[index] = updated
    cancelRename()
  } catch (error) {
    theToast.error(
      error instanceof ApiError && error.message
        ? error.message
        : String(t('common.requestFailed')),
    )
  }
}
const addLink = async () => {
  if (!linkUrl.value) {
    theToast.error(String(t('storageFileList.linkMissing')))
    return
  }
  creatingLink.value = true
  try {
    await createLink({
      url: linkUrl.value,
      name: linkName.value || undefined,
    })
    linkUrl.value = ''
    linkName.value = ''
    await load()
  } catch (error) {
    theToast.error(
      error instanceof ApiError && error.message
        ? error.message
        : String(t('common.requestFailed')),
    )
  } finally {
    creatingLink.value = false
  }
}

const remove = async (id: string) => {
  busyId.value = id
  try {
    await deleteFile(id)
    files.value = files.value.filter((file) => file.id !== id)
  } catch (error) {
    theToast.error(
      error instanceof ApiError && error.message
        ? error.message
        : String(t('common.requestFailed')),
    )
  } finally {
    busyId.value = ''
  }
}

onMounted(() => {
  void load()
})
</script>
