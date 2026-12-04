<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="w-full">
      <div class="flex flex-row items-center justify-between mb-3">
        <h1 class="text-[var(--color-text-primary)] font-bold text-lg">
          {{ t('passkeySetting.title') }}
        </h1>
        <BaseEditCapsule
          :editing="editMode"
          :apply-title="t('commonUi.apply')"
          :cancel-title="t('commonUi.cancel')"
          :edit-title="t('commonUi.edit')"
          :busy="saving"
          @apply="save"
          @toggle="editMode = !editMode"
        />
      </div>

      <p class="text-sm text-[var(--color-text-muted)] mb-2">{{ t('passkeySetting.description') }}</p>

      <div class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]">
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('passkeySetting.enabled') }}:</h2>
        <BaseSwitch v-model="form.enabled" :disabled="!editMode" />
      </div>

      <div class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]">
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('passkeySetting.rpDisplayName') }}:</h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate">
          {{ form.rp_display_name || t('commonUi.none') }}
        </span>
        <BaseInput
          v-else
          v-model="form.rp_display_name"
          type="text"
          :placeholder="t('passkeySetting.rpDisplayNamePlaceholder')"
          class="w-full py-1!"
        />
      </div>

      <div class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]">
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('passkeySetting.rpId') }}:</h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate">
          {{ form.rp_id || t('commonUi.none') }}
        </span>
        <BaseInput
          v-else
          v-model="form.rp_id"
          type="text"
          :placeholder="t('passkeySetting.rpIdPlaceholder')"
          class="w-full py-1!"
        />
      </div>

      <div class="flex flex-row items-start gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]">
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('passkeySetting.rpOrigins') }}:</h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate">
          {{ originsText || t('commonUi.none') }}
        </span>
        <BaseTextArea
          v-else
          v-model="originsText"
          :placeholder="t('passkeySetting.originsPlaceholder')"
          class="w-full"
        />
      </div>
    </div>
  </PanelCard>
</template>

<script setup lang="ts">
import PanelCard from '@/layout/PanelCard.vue'
import BaseInput from '@/components/common/BaseInput.vue'
import BaseSwitch from '@/components/common/BaseSwitch.vue'
import BaseTextArea from '@/components/common/BaseTextArea.vue'
import BaseEditCapsule from '@/components/common/BaseEditCapsule.vue'
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiError, getSettings, updateSettings, type PasskeySettings } from '@/api'
import { theToast } from '@/utils/toast'

const { t } = useI18n()

const DEFAULT_PASSKEY_SETTINGS: PasskeySettings = {
  enabled: false,
  rp_display_name: 'Ech0',
  rp_id: '',
  rp_origins: [],
}

const form = ref<PasskeySettings>({ ...DEFAULT_PASSKEY_SETTINGS, rp_origins: [] })
const originsText = ref<string>('')
const editMode = ref<boolean>(false)
const saving = ref<boolean>(false)

async function loadPasskeySettings() {
  try {
    const group = await getSettings('setting.auth.passkey')
    form.value = {
      ...DEFAULT_PASSKEY_SETTINGS,
      ...(group.value as Partial<PasskeySettings>),
      rp_origins: (group.value as Partial<PasskeySettings>).rp_origins ?? [],
    }
    originsText.value = form.value.rp_origins.join(', ')
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 403) {
      theToast.error(String(t('common.requestFailed')))
    }
  }
}

async function save() {
  if (saving.value) return
  const origins = originsText.value
    .split(',')
    .map((origin) => origin.trim())
    .filter(Boolean)
  if (origins.some((origin) => !/^https?:\/\//.test(origin))) {
    theToast.error(String(t('passkeySetting.originsMustBeHttp')))
    return
  }
  saving.value = true
  try {
    const group = await updateSettings('setting.auth.passkey', { ...form.value, rp_origins: origins })
    form.value = {
      ...DEFAULT_PASSKEY_SETTINGS,
      ...(group.value as Partial<PasskeySettings>),
      rp_origins: (group.value as Partial<PasskeySettings>).rp_origins ?? [],
    }
    originsText.value = form.value.rp_origins.join(', ')
    editMode.value = false
  } catch (error) {
    if (error instanceof ApiError && error.message) theToast.error(error.message)
    else theToast.error(String(t('common.requestFailed')))
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  void loadPasskeySettings()
})
</script>

<style scoped></style>
