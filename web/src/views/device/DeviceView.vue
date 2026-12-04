<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import BaseOtpInput from '@/components/common/BaseOtpInput.vue'
import BaseButton from '@/components/common/BaseButton.vue'
import { ApiError, approveDevice } from '@/api'
import { resolveAvatarUrl } from '@/utils/asset'
import { useSettingStore, useUserStore } from '@/stores'
import { theToast } from '@/utils/toast'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const userStore = useUserStore()
const settingStore = useSettingStore()
const { user } = storeToRefs(userStore)
const { SystemSetting } = storeToRefs(settingStore)

/** Codes are 8 letters/digits; the hyphen is decoration the server strips anyway. */
function sanitizeCode(raw: string) {
  return raw
    .toUpperCase()
    .replace(/[^A-Z0-9]/g, '')
    .slice(0, 8)
}

const userCode = ref(sanitizeCode(typeof route.query.code === 'string' ? route.query.code : ''))
const approved = ref(false)
const approving = ref(false)
const approveFailed = ref(false)

const siteName = computed(() => String(SystemSetting.value?.serverName || 'Ech0'))
const accountAvatar = computed(() =>
  resolveAvatarUrl(
    user.value?.avatarFileId ? `/files/${user.value.avatarFileId}/content` : undefined,
  ),
)
const username = computed(() => user.value?.username || '')
const canApprove = computed(() => userStore.isAdmin)

const codeReady = computed(() => userCode.value.length === 8)
const formattedCode = computed(() =>
  codeReady.value ? `${userCode.value.slice(0, 4)}-${userCode.value.slice(4)}` : '',
)
const approveSucceeded = ref(false)
const codeStatus = computed<'idle' | 'success' | 'error'>(() => {
  if (approveSucceeded.value) return 'success'
  return approveFailed.value ? 'error' : 'idle'
})
const codeSlotLabel = (index: number, total: number) =>
  String(t('devicePage.codeSlotLabel', { index: index + 1, total }))

let successTimer: ReturnType<typeof setTimeout> | undefined

async function approve() {
  if (!codeReady.value || approving.value) return
  approving.value = true
  approveFailed.value = false
  try {
    await approveDevice(userCode.value)
    approveSucceeded.value = true
    successTimer = setTimeout(() => {
      approved.value = true
    }, 760)
  } catch (error) {
    approveFailed.value = true
    if (error instanceof ApiError && error.message) theToast.error(error.message)
    else theToast.error(String(t('devicePage.approveFailed')))
  } finally {
    approving.value = false
  }
}

/** Logout keeps the code in the URL so the next account lands back on the approval. */
async function switchAccount() {
  const target = formattedCode.value ? `/device?code=${formattedCode.value}` : '/device'
  await userStore.logout()
  await router.push({ name: 'auth', query: { redirect: target } })
}

onBeforeUnmount(() => {
  clearTimeout(successTimer)
})
</script>

<template>
  <main class="flex justify-center items-center min-h-screen px-4 py-10">
    <div class="w-[min(92vw,25rem)]">
      <header class="flex flex-col items-center text-center">
        <span class="text-lg italic font-bold font-serif text-[var(--color-text-muted)]">
          {{ siteName }}
        </span>
      </header>

      <div
        class="mt-5 flex items-center gap-2.5 rounded-[var(--radius-md)] bg-[var(--color-bg-muted)] px-3 py-2"
      >
        <img
          :src="accountAvatar"
          alt=""
          loading="lazy"
          class="w-6 h-6 shrink-0 rounded-full object-cover ring-1 ring-[var(--color-border-subtle)]"
        />
        <p class="flex min-w-0 flex-1 items-baseline gap-1.5 text-xs">
          <span class="shrink-0 text-[var(--color-text-muted)]">{{
            t('devicePage.signedInAs')
          }}</span>
          <span class="truncate font-medium text-[var(--color-text-primary)]">{{ username }}</span>
        </p>
        <button
          type="button"
          class="shrink-0 cursor-pointer text-xs text-[var(--color-accent)] hover:opacity-80"
          @click="switchAccount"
        >
          {{ t('devicePage.switchAccount') }}
        </button>
      </div>

      <div v-if="approved" class="mt-10 text-center">
        <p class="text-sm text-[var(--color-text-primary)]">{{ t('devicePage.approved') }}</p>
        <BaseButton class="mt-4 px-3 py-1.5 text-sm" @click="router.push({ name: 'home' })">
          {{ t('devicePage.backHome') }}
        </BaseButton>
      </div>

      <div v-else class="mt-9">
        <BaseOtpInput
          v-model="userCode"
          :label="t('devicePage.codeLabel')"
          :length="8"
          :status="codeStatus"
          :disabled="approving || approveSucceeded"
          :slot-label="codeSlotLabel"
          autofocus
        />
        <p v-if="approveFailed" class="mt-2 text-xs text-[var(--color-danger)]">
          {{ t('devicePage.lookupFailed') }}
        </p>
        <p v-else class="mt-2 text-xs text-[var(--color-text-muted)]">
          {{ t('devicePage.codeHelp') }}
        </p>

        <button
          type="button"
          :disabled="approving || !codeReady || !canApprove"
          class="mt-6 w-full cursor-pointer px-4 py-2.5 rounded-[var(--radius-md)] bg-[var(--color-accent)] text-[var(--dialog-confirm-text-color)] text-sm font-semibold transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
          @click="approve"
        >
          {{ approving ? t('devicePage.approving') : t('devicePage.approve') }}
        </button>
        <p v-if="!canApprove" class="mt-2 text-xs text-[var(--color-danger)]">
          {{ t('devicePage.adminRequired') }}
        </p>

        <p class="mt-8 text-xs leading-relaxed text-[var(--color-text-muted)]">
          {{ t('devicePage.securityHint') }}
        </p>
      </div>
    </div>
  </main>
</template>
