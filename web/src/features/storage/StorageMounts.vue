<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="mb-3">
      <h1 class="text-lg font-bold text-[var(--color-text-primary)]">
        {{ t('storagePage.mountsTitle') }}
      </h1>
      <p class="text-sm text-[var(--color-text-muted)]">{{ t('storagePage.mountsDescription') }}</p>
    </div>

    <TheLoadingIndicator v-if="loading" size="sm" />
    <p
      v-else-if="mounts.length === 0"
      class="py-6 text-center text-sm text-[var(--color-text-muted)]"
    >
      {{ t('storagePage.mountsEmpty') }}
    </p>
    <div v-else class="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
      <article
        v-for="mount in mounts"
        :key="mount.id"
        class="rounded-lg border border-[var(--color-border-subtle)] bg-[var(--color-bg-muted)]/30 p-3"
      >
        <div class="flex items-start justify-between gap-2">
          <div class="min-w-0">
            <h2 class="truncate text-sm font-semibold text-[var(--color-text-primary)]">
              {{ mount.label || mount.id }}
            </h2>
            <p class="truncate text-xs text-[var(--color-text-muted)]">{{ mount.id }}</p>
          </div>
          <span
            class="shrink-0 rounded px-1.5 py-0.5 text-xs"
            :class="
              mount.enabled && mount.ready
                ? 'bg-[var(--color-accent-soft)] text-[var(--color-accent)]'
                : 'bg-[var(--color-border-subtle)] text-[var(--color-text-muted)]'
            "
          >
            {{ mount.enabled && mount.ready ? t('storagePage.usable') : t('storagePage.unusable') }}
          </span>
        </div>
        <dl class="mt-3 grid grid-cols-2 gap-2 text-xs">
          <div>
            <dt class="text-[var(--color-text-muted)]">{{ t('storagePage.kind') }}</dt>
            <dd class="text-[var(--color-text-secondary)]">{{ mount.type }}</dd>
          </div>
          <div>
            <dt class="text-[var(--color-text-muted)]">{{ t('storagePage.maxObjectSize') }}</dt>
            <dd class="text-[var(--color-text-secondary)]">
              {{ formatSize(mount.maxObjectSize) }}
            </dd>
          </div>
        </dl>
      </article>
    </div>
  </PanelCard>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listStorages, type StorageMount } from '@/api'
import { theToast } from '@/utils/toast'
import PanelCard from '@/layout/PanelCard.vue'
import TheLoadingIndicator from '@/components/common/TheLoadingIndicator.vue'

const { t } = useI18n()
const mounts = ref<StorageMount[]>([])
const loading = ref(false)

const formatSize = (size: number) => {
  if (!Number.isFinite(size) || size <= 0) return '—'
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  if (size < 1024 * 1024 * 1024) return `${(size / 1024 / 1024).toFixed(1)} MB`
  return `${(size / 1024 / 1024 / 1024).toFixed(1)} GB`
}

onMounted(async () => {
  loading.value = true
  try {
    mounts.value = await listStorages()
  } catch {
    theToast.error(String(t('common.requestFailed')))
  } finally {
    loading.value = false
  }
})
</script>
