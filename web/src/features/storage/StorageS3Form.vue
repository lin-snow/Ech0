<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="w-full">
      <div class="flex flex-row items-center justify-between mb-3">
        <h1 class="text-[var(--color-text-primary)] font-bold text-lg">
          {{ t('storageSetting.title') }}
        </h1>
        <div class="flex flex-row items-center justify-end">
          <BaseEditCapsule
            :editing="storageEditMode"
            :apply-title="t('commonUi.apply')"
            :cancel-title="t('commonUi.cancel')"
            :edit-title="t('commonUi.edit')"
            :busy="saving"
            @apply="handleUpdateS3Setting"
            @toggle="storageEditMode = !storageEditMode"
          />
        </div>
      </div>

      <div
        v-for="field in switchFields"
        :key="field.key"
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] h-10"
      >
        <h2
          :v-tooltip="field.hint ? t(field.hint) : undefined"
          class="font-semibold min-w-30 w-max shrink-0 whitespace-nowrap"
        >
          {{ t(field.label) }}:
        </h2>
        <BaseSwitch v-model="form[field.key]" :disabled="!storageEditMode" />
      </div>

      <div
        v-for="field in textFields"
        :key="field.key"
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 h-10"
      >
        <h2 class="font-semibold min-w-30 w-max shrink-0 whitespace-nowrap">
          {{ t(field.label) }}:
        </h2>
        <span
          v-if="!storageEditMode"
          class="flex-1 min-w-0 truncate inline-block align-middle"
          v-tooltip="displayValue(field.key)"
          style="vertical-align: middle"
        >
          {{ displayValue(field.key) }}
        </span>
        <BaseInput
          v-else
          v-model="form[field.key]"
          :type="field.secret ? 'password' : 'text'"
          :placeholder="t(field.placeholder)"
          class="w-full py-1!"
        />
      </div>
    </div>
  </PanelCard>
</template>

<script setup lang="ts">
import PanelCard from '@/layout/PanelCard.vue'
import BaseInput from '@/components/common/BaseInput.vue'
import BaseSwitch from '@/components/common/BaseSwitch.vue'
import BaseEditCapsule from '@/components/common/BaseEditCapsule.vue'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiError, getSettings, updateSettings, type StorageSettings } from '@/api'
import { theToast } from '@/utils/toast'

type TextKey = 'endpoint' | 'region' | 'bucket' | 'access_key' | 'secret_key'
type SwitchKey = 'enabled' | 'use_ssl' | 'force_path_style'

const { t } = useI18n()

const DEFAULT_STORAGE_SETTINGS: StorageSettings = {
  enabled: false,
  endpoint: '',
  region: 'us-east-1',
  bucket: '',
  access_key: '',
  secret_key: '',
  use_ssl: true,
  force_path_style: false,
}

const form = ref<StorageSettings>({ ...DEFAULT_STORAGE_SETTINGS })
const storageEditMode = ref<boolean>(false)
const saving = ref<boolean>(false)
const hasSecret = ref<boolean>(false)

const switchFields: { key: SwitchKey; label: string; hint?: string }[] = [
  { key: 'enabled', label: 'storageSetting.enableS3' },
  { key: 'use_ssl', label: 'storageSetting.enableSsl' },
  {
    key: 'force_path_style',
    label: 'storageSetting.usePathStyle',
    hint: 'storageSetting.usePathStyleHint',
  },
]

const textFields: { key: TextKey; label: string; placeholder: string; secret?: boolean }[] = [
  {
    key: 'endpoint',
    label: 'storageSetting.endpoint',
    placeholder: 'storageSetting.endpointPlaceholder',
  },
  {
    key: 'region',
    label: 'storageSetting.region',
    placeholder: 'storageSetting.regionPlaceholder',
  },
  {
    key: 'bucket',
    label: 'storageSetting.bucket',
    placeholder: 'storageSetting.bucketPlaceholder',
  },
  {
    key: 'access_key',
    label: 'storageSetting.accessKey',
    placeholder: 'storageSetting.accessKeyPlaceholder',
  },
  {
    key: 'secret_key',
    label: 'storageSetting.secretKey',
    placeholder: 'storageSetting.secretKeyPlaceholder',
    secret: true,
  },
]

const displayValue = (key: TextKey) => {
  if (!form.value[key]) return String(t('commonUi.none'))
  if (key === 'secret_key') return '******'
  return form.value[key]
}

async function loadStorageSettings() {
  try {
    const group = await getSettings('setting.storage')
    form.value = { ...DEFAULT_STORAGE_SETTINGS, ...(group.value as Partial<StorageSettings>) }
    hasSecret.value = Boolean(group.secretSet?.secret_key)
    if (hasSecret.value) form.value.secret_key = ''
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 403) {
      theToast.error(String(t('common.requestFailed')))
    }
  }
}

const handleUpdateS3Setting = async () => {
  if (saving.value) return
  saving.value = true
  try {
    const group = await updateSettings('setting.storage', form.value)
    form.value = { ...DEFAULT_STORAGE_SETTINGS, ...(group.value as Partial<StorageSettings>) }
    hasSecret.value = Boolean(group.secretSet?.secret_key)
    if (hasSecret.value) form.value.secret_key = ''
    storageEditMode.value = false
  } catch (error) {
    if (error instanceof ApiError && error.message) theToast.error(error.message)
    else theToast.error(String(t('common.requestFailed')))
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  void loadStorageSettings()
})
</script>

<style scoped></style>
