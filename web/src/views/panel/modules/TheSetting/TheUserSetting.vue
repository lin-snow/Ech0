<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="w-full">
      <div class="flex flex-row items-center justify-between mb-3">
        <h1 class="text-[var(--color-text-primary)] font-bold text-lg">
          {{ t('userSetting.title') }}
        </h1>
        <div class="flex flex-row items-center justify-end">
          <BaseEditCapsule
            :editing="editMode"
            :apply-title="t('commonUi.apply')"
            :cancel-title="t('commonUi.cancel')"
            :edit-title="t('commonUi.edit')"
            :busy="saving"
            @apply="handleUpdateUser"
            @toggle="toggleEdit"
          />
        </div>
      </div>

      <div class="flex justify-start items-center mb-2">
        <img
          :src="avatarSrc"
          :alt="t('userSetting.avatarAlt')"
          loading="lazy"
          decoding="async"
          class="w-12 h-12 rounded-full ml-2 mr-9 ring-1 ring-[var(--color-border-subtle)] shadow-[var(--shadow-sm)]"
        />
        <div>
          <input
            ref="fileInput"
            class="hidden"
            type="file"
            accept="image/*"
            @change="handleUploadImage"
          />
          <BaseButton
            v-if="editMode"
            class="rounded-md text-center w-auto text-align-center h-8 md:ml-5"
            :disabled="uploadingAvatar"
            @click="handTriggerUpload"
          >
            {{ t('userSetting.changeAvatar') }}
          </BaseButton>
          <StoragePicker v-if="editMode" v-model="storageId" class="mt-2 md:ml-5" />
        </div>
      </div>

      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 min-h-10 py-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-36 shrink-0 break-words leading-5">
          {{ t('userSetting.role') }}:
        </h2>
        <span
          v-if="roleBadge"
          class="inline-flex shrink-0 items-center rounded-full px-2.5 py-0.5 text-xs font-medium ring-1 ring-inset"
          :class="roleBadge.className"
        >
          {{ roleBadge.label }}
        </span>
      </div>

      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 min-h-10 py-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-36 shrink-0 break-words leading-5">
          {{ t('userSetting.username') }}:
        </h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate" v-tooltip="user?.username">{{
          user?.username
        }}</span>
        <BaseInput
          v-else
          v-model="userInfo.username"
          type="text"
          :placeholder="t('userSetting.usernamePlaceholder')"
          class="w-full max-w-52 py-1!"
        />
      </div>

      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 min-h-10 py-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-36 shrink-0 break-words leading-5">
          {{ t('userSetting.password') }}:
        </h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate">******</span>
        <div v-else class="flex w-full max-w-72 flex-col gap-1">
          <BaseInput
            v-model="currentPassword"
            type="password"
            :placeholder="t('userSetting.currentPasswordPlaceholder')"
            autocomplete="current-password"
          />
          <BaseInput
            v-model="newPassword"
            type="password"
            :placeholder="t('userSetting.passwordPlaceholder')"
            autocomplete="new-password"
          />
        </div>
      </div>
      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 min-h-10 py-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-36 shrink-0 break-words leading-5">
          {{ t('userSetting.email') }}:
        </h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate" v-tooltip="user?.email || ''">{{
          user?.email || '-'
        }}</span>
        <BaseInput
          v-else
          v-model="userInfo.email"
          type="email"
          :placeholder="t('userSetting.emailPlaceholder')"
          class="w-full max-w-52 py-1!"
        />
      </div>
      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 min-h-10 py-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-36 shrink-0 break-words leading-5">
          {{ t('userSetting.locale') }}:
        </h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate">{{ localeLabel }}</span>
        <div v-else class="w-full max-w-52">
          <BaseSelect v-model="userInfo.locale" :options="localeOptions" class="w-full h-8" />
        </div>
      </div>
    </div>
  </PanelCard>
</template>

<script setup lang="ts">
import PanelCard from '@/layout/PanelCard.vue'
import BaseButton from '@/components/common/BaseButton.vue'
import BaseInput from '@/components/common/BaseInput.vue'
import BaseSelect from '@/components/common/BaseSelect.vue'
import BaseEditCapsule from '@/components/common/BaseEditCapsule.vue'
import { computed, onMounted, ref } from 'vue'
import { ApiError, changePassword, fileContentURL, updateCurrentUser, uploadFiles } from '@/api'
import { theToast } from '@/utils/toast'
import StoragePicker from '@/features/storage/StoragePicker.vue'
import { storeToRefs } from 'pinia'
import { useUserStore } from '@/stores'
import { useI18n } from 'vue-i18n'
import { setI18nLocale, LOCALE_ENDONYMS, LOCALE_OPTIONS, type AppLocale } from '@/locales'

const userStore = useUserStore()
const { t } = useI18n()
const { user } = storeToRefs(userStore)

const userInfo = ref({
  username: '',
  email: '',
  avatarFileId: '',
  locale: 'zh-CN',
  timezone: '',
  expectedVersion: '',
})
const currentPassword = ref<string>('')
const newPassword = ref<string>('')

const editMode = ref<boolean>(false)
const saving = ref<boolean>(false)
const uploadingAvatar = ref<boolean>(false)
const storageId = ref('')
const avatarSrc = computed(() =>
  userInfo.value.avatarFileId ? fileContentURL(userInfo.value.avatarFileId) : '/Ech0.svg',
)

const roleBadge = computed<{ label: string; className: string } | null>(() => {
  if (!user.value) return null
  if (user.value.role === 'owner') {
    return {
      label: String(t('userSetting.roleOwner')),
      className:
        'bg-[var(--color-bg-muted)] text-[var(--color-text-primary)] ring-[var(--color-border-subtle)]',
    }
  }
  if (user.value.role === 'admin') {
    return {
      label: String(t('userSetting.roleAdmin')),
      className:
        'bg-[var(--color-bg-muted)] text-[var(--color-text-primary)] ring-[var(--color-border-subtle)]',
    }
  }
  return {
    label: String(t('userSetting.roleMember')),
    className: 'text-[var(--color-text-muted)] ring-[var(--color-border-subtle)]',
  }
})

const localeOptions = LOCALE_OPTIONS
const localeLabel = computed(
  () => LOCALE_ENDONYMS[userInfo.value.locale as AppLocale] || LOCALE_ENDONYMS['zh-CN'],
)

function syncFromUser() {
  const current = user.value
  if (!current) return
  userInfo.value = {
    username: current.username,
    email: current.email || '',
    avatarFileId: current.avatarFileId || '',
    locale: current.locale || 'zh-CN',
    timezone: current.timezone || '',
    expectedVersion: current.version || '',
  }
}

function toggleEdit() {
  if (editMode.value) {
    syncFromUser()
    currentPassword.value = ''
    newPassword.value = ''
  }
  editMode.value = !editMode.value
}

const toastError = (error: unknown) => {
  if (error instanceof ApiError && error.message) theToast.error(error.message)
  else theToast.error(String(t('common.requestFailed')))
}

const handleUpdateUser = async () => {
  if (saving.value) return
  if (newPassword.value && !currentPassword.value) {
    theToast.error(String(t('userSetting.currentPasswordRequired')))
    return
  }

  saving.value = true
  try {
    await updateCurrentUser({
      username: userInfo.value.username,
      email: userInfo.value.email,
      avatarFileId: userInfo.value.avatarFileId,
      locale: userInfo.value.locale,
      timezone: userInfo.value.timezone,
      expectedVersion: userInfo.value.expectedVersion || undefined,
    })
    if (newPassword.value) {
      await changePassword(currentPassword.value, newPassword.value)
    }
    await userStore.refresh()
    syncFromUser()
    void setI18nLocale(userInfo.value.locale)
    editMode.value = false
    currentPassword.value = ''
    newPassword.value = ''
  } catch (error) {
    toastError(error)
  } finally {
    saving.value = false
  }
}

const fileInput = ref<HTMLInputElement | null>(null)
const handTriggerUpload = () => {
  fileInput.value?.click()
}

const handleUploadImage = async (event: Event) => {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  if (!file) return

  if (!storageId.value) {
    theToast.error(String(t('storagePicker.choose')))
    target.value = ''
    return
  }
  uploadingAvatar.value = true
  const uploaded = await theToast
    .promise(uploadFiles([file], { storageId: storageId.value }), {
      loading: String(t('userSetting.avatarUploading')),
      success: String(t('userSetting.avatarUploadSuccess')),
      error: String(t('userSetting.uploadFailed')),
    })
    .catch(() => null)
    .finally(() => {
      uploadingAvatar.value = false
      target.value = ''
    })

  const avatar = uploaded?.[0]
  if (avatar) userInfo.value.avatarFileId = avatar.id
}

onMounted(() => {
  syncFromUser()
})
</script>

<style scoped></style>
