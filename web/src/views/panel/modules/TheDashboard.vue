<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div class="w-full px-2 flex flex-col gap-3">
    <PanelCard>
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 class="text-lg font-bold text-[var(--color-text-primary)]">
            {{ t('dashboardPage.title') }}
          </h1>
          <p class="mt-1 text-sm text-[var(--color-text-muted)]">
            {{ t('dashboardPage.subtitle') }}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <BaseButton class="h-8 rounded-md px-3 text-xs" @click="router.push('/publish')">
            {{ t('dashboardPage.writeEcho') }}
          </BaseButton>
          <BaseButton class="h-8 rounded-md px-3 text-xs" @click="router.push('/panel/comment')">
            {{ t('dashboardPage.manageComments') }}
          </BaseButton>
          <BaseButton class="h-8 rounded-md px-3 text-xs" @click="router.push('/')">
            {{ t('dashboardPage.viewSite') }}
          </BaseButton>
        </div>
      </div>
    </PanelCard>

    <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <PanelCard>
        <div class="text-xs text-[var(--color-text-muted)]">{{ t('dashboardPage.todayEchoes') }}</div>
        <div class="mt-1 text-2xl font-bold text-[var(--color-text-primary)] tabular-nums">
          {{ loading ? '—' : todayLabel }}
        </div>
      </PanelCard>
      <PanelCard>
        <div class="text-xs text-[var(--color-text-muted)]">{{ t('dashboardPage.tags') }}</div>
        <div class="mt-1 text-2xl font-bold text-[var(--color-text-primary)] tabular-nums">
          {{ loading ? '—' : tagCount }}
        </div>
      </PanelCard>
      <PanelCard>
        <div class="text-xs text-[var(--color-text-muted)]">{{ t('dashboardPage.siteTitle') }}</div>
        <div class="mt-1 truncate text-lg font-bold text-[var(--color-text-primary)]">
          {{ settingStore.SystemSetting.siteTitle || 'Ech0' }}
        </div>
      </PanelCard>
      <PanelCard>
        <div class="text-xs text-[var(--color-text-muted)]">{{ t('dashboardPage.registration') }}</div>
        <div class="mt-1 text-lg font-bold text-[var(--color-text-primary)]">
          {{
            settingStore.SystemSetting.allowRegister
              ? t('dashboardPage.registrationOpen')
              : t('dashboardPage.registrationClosed')
          }}
        </div>
      </PanelCard>
    </div>

    <div class="grid gap-3 lg:grid-cols-2">
      <PanelCard>
        <div class="flex items-center justify-between mb-2">
          <h2 class="text-sm font-bold text-[var(--color-text-primary)]">
            {{ t('dashboardPage.recentEchoes') }}
          </h2>
          <button
            type="button"
            class="text-xs text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)]"
            @click="router.push('/')"
          >
            {{ t('dashboardPage.viewAll') }}
          </button>
        </div>
        <TheLoadingIndicator v-if="loading" size="sm" />
        <p v-else-if="recentEchoes.length === 0" class="text-sm text-[var(--color-text-muted)]">
          {{ t('dashboardPage.empty') }}
        </p>
        <ul v-else class="flex flex-col gap-2">
          <li v-for="echo in recentEchoes" :key="echo.id" class="border-b border-[var(--color-border-subtle)] pb-2 last:border-0 last:pb-0">
            <button type="button" class="w-full text-left" @click="router.push(`/echo/${echo.id}`)">
              <p class="text-sm text-[var(--color-text-primary)] line-clamp-2">
                {{ echo.content || t('dashboardPage.empty') }}
              </p>
              <p class="mt-0.5 text-xs text-[var(--color-text-muted)]">
                {{ formatDate(echo.createdAt) }}
              </p>
            </button>
          </li>
        </ul>
      </PanelCard>

      <PanelCard>
        <div class="flex items-center justify-between mb-2">
          <h2 class="text-sm font-bold text-[var(--color-text-primary)]">
            {{ t('dashboardPage.recentComments') }}
          </h2>
          <button
            type="button"
            class="text-xs text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)]"
            @click="router.push('/panel/comment')"
          >
            {{ t('dashboardPage.viewAll') }}
          </button>
        </div>
        <TheLoadingIndicator v-if="loading" size="sm" />
        <p v-else-if="recentComments.length === 0" class="text-sm text-[var(--color-text-muted)]">
          {{ t('dashboardPage.empty') }}
        </p>
        <ul v-else class="flex flex-col gap-2">
          <li
            v-for="comment in recentComments"
            :key="comment.id"
            class="border-b border-[var(--color-border-subtle)] pb-2 last:border-0 last:pb-0"
          >
            <p class="text-xs font-semibold text-[var(--color-text-primary)]">
              {{ comment.authorName }}
            </p>
            <p class="text-sm text-[var(--color-text-secondary)] line-clamp-2">
              {{ comment.content }}
            </p>
            <p class="mt-0.5 text-xs text-[var(--color-text-muted)]">
              {{ formatDate(comment.createdAt) }}
            </p>
          </li>
        </ul>
      </PanelCard>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { listComments, listEchos, listTags, type Comment, type Echo } from '@/api'
import { useSettingStore } from '@/stores'
import { formatDate } from '@/utils/other'
import PanelCard from '@/layout/PanelCard.vue'
import BaseButton from '@/components/common/BaseButton.vue'
import TheLoadingIndicator from '@/components/common/TheLoadingIndicator.vue'

const { t } = useI18n()
const router = useRouter()
const settingStore = useSettingStore()

const loading = ref(true)
const todayCount = ref(0)
const todayCapped = ref(false)
const tagCount = ref(0)
const recentEchoes = ref<Echo[]>([])
const recentComments = ref<Comment[]>([])
const todayLabel = computed(() =>
  todayCapped.value ? `${todayCount.value}+` : String(todayCount.value),
)

const startOfToday = () => {
  const now = new Date()
  return new Date(now.getFullYear(), now.getMonth(), now.getDate())
}

const load = async () => {
  loading.value = true
  try {
    const [latest, tags, comments] = await Promise.all([
      listEchos({ pageSize: 5 }),
      listTags(),
      listComments({ pageSize: 5 }),
    ])
    todayCount.value = 0
    todayCapped.value = false
    let pageToken = ''
    for (let page = 0; page < 50; page += 1) {
      const result = await listEchos({
        pageSize: 100,
        pageToken,
        dateFrom: startOfToday(),
        sortOrder: 'desc',
      })
      todayCount.value += result.items.length
      pageToken = result.nextPageToken
      if (!pageToken) break
      if (page === 49) todayCapped.value = true
    }
    recentEchoes.value = latest.items
    tagCount.value = tags.items.length
    recentComments.value = comments.items
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load()
})
</script>
