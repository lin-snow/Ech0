<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="w-full">
      <div class="flex flex-row items-center justify-between mb-3">
        <h1 class="text-[var(--color-text-primary)] font-bold text-lg">
          {{ t('captchaSetting.title') }}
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

      <p class="text-sm text-[var(--color-text-muted)] mb-2">
        {{ t('captchaSetting.description') }}
      </p>

      <div
        class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]"
      >
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('captchaSetting.enabled') }}:</h2>
        <BaseSwitch v-model="form.enabled" :disabled="!editMode" />
      </div>

      <div
        class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]"
      >
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('captchaSetting.protectLogin') }}:</h2>
        <BaseSwitch v-model="form.protect_login" :disabled="!editMode || !form.enabled" />
      </div>

      <div
        class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]"
      >
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('captchaSetting.protectRegister') }}:</h2>
        <BaseSwitch v-model="form.protect_register" :disabled="!editMode || !form.enabled" />
      </div>

      <div
        class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]"
      >
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('captchaSetting.protectComment') }}:</h2>
        <BaseSwitch v-model="form.protect_comment" :disabled="!editMode || !form.enabled" />
      </div>

      <div
        class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]"
      >
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('captchaSetting.difficulty') }}:</h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate">{{ form.difficulty }}</span>
        <BaseInput
          v-else
          v-model="difficultyText"
          type="number"
          :placeholder="t('captchaSetting.difficultyHint')"
          class="w-full py-1!"
        />
      </div>

      <p v-if="editMode" class="text-xs text-[var(--color-text-muted)]">
        {{ t('captchaSetting.difficultyHint') }}
      </p>
    </div>
  </PanelCard>
</template>

<script setup lang="ts">
import PanelCard from '@/layout/PanelCard.vue'
import BaseInput from '@/components/common/BaseInput.vue'
import BaseSwitch from '@/components/common/BaseSwitch.vue'
import BaseEditCapsule from '@/components/common/BaseEditCapsule.vue'
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiError, getSettings, updateSettings, type CaptchaSettings } from '@/api'
import { theToast } from '@/utils/toast'

const { t } = useI18n()

const DEFAULT_CAPTCHA_SETTINGS: CaptchaSettings = {
  enabled: false,
  protect_login: true,
  protect_register: true,
  protect_comment: true,
  difficulty: 4,
}

const form = ref<CaptchaSettings>({ ...DEFAULT_CAPTCHA_SETTINGS })
const difficultyText = ref<string>(String(DEFAULT_CAPTCHA_SETTINGS.difficulty))
const editMode = ref<boolean>(false)
const saving = ref<boolean>(false)

function applyGroup(value: Partial<CaptchaSettings>) {
  form.value = { ...DEFAULT_CAPTCHA_SETTINGS, ...value }
  difficultyText.value = String(form.value.difficulty)
}

async function loadCaptchaSettings() {
  try {
    const group = await getSettings('setting.auth.captcha')
    applyGroup(group.value as Partial<CaptchaSettings>)
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 403) {
      theToast.error(String(t('common.requestFailed')))
    }
  }
}

async function save() {
  if (saving.value) return
  const difficulty = Number(difficultyText.value)
  if (!Number.isInteger(difficulty) || difficulty < 2 || difficulty > 6) {
    theToast.error(String(t('captchaSetting.difficultyInvalid')))
    return
  }
  saving.value = true
  try {
    const group = await updateSettings('setting.auth.captcha', { ...form.value, difficulty })
    applyGroup(group.value as Partial<CaptchaSettings>)
    editMode.value = false
  } catch (error) {
    if (error instanceof ApiError && error.message) theToast.error(error.message)
    else theToast.error(String(t('common.requestFailed')))
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  void loadCaptchaSettings()
})
</script>

<style scoped></style>
