<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="w-full">
      <div class="flex flex-row items-center justify-between mb-3">
        <div>
          <h1 class="text-[var(--color-text-primary)] font-bold text-lg">{{ title }}</h1>
          <p v-if="description" class="text-sm text-[var(--color-text-muted)]">{{ description }}</p>
        </div>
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

      <div
        v-for="field in fields"
        :key="field.key"
        class="flex flex-row items-center justify-start gap-2 text-[var(--color-text-secondary)] min-h-10 py-1"
      >
        <h2 class="font-semibold min-w-30 w-max shrink-0 whitespace-nowrap">
          {{ t(field.label) }}:
        </h2>

        <BaseSwitch
          v-if="field.type === 'switch'"
          v-model="form[field.key] as boolean"
          :disabled="!editMode"
        />
        <BaseSelect
          v-else-if="field.type === 'select'"
          v-model="form[field.key] as string"
          :options="field.options ?? []"
          :disabled="!editMode"
          class="w-fit h-8"
        />
        <template v-else>
          <span
            v-if="!editMode"
            class="flex-1 min-w-0 truncate"
            v-tooltip="displayValue(field)"
          >
            {{ displayValue(field) }}
          </span>
          <BaseInput
            v-else
            v-model="form[field.key] as string"
            :type="field.type === 'password' ? 'password' : 'text'"
            :placeholder="field.placeholder ? t(field.placeholder) : ''"
            class="w-full py-1!"
          />
        </template>
      </div>
    </div>
  </PanelCard>
</template>

<script setup lang="ts">
import PanelCard from '@/layout/PanelCard.vue'
import BaseInput from '@/components/common/BaseInput.vue'
import BaseSwitch from '@/components/common/BaseSwitch.vue'
import BaseSelect from '@/components/common/BaseSelect.vue'
import BaseEditCapsule from '@/components/common/BaseEditCapsule.vue'
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiError, getSettings, updateSettings, type SettingKey } from '@/api'
import { theToast } from '@/utils/toast'

export interface GroupField {
  key: string
  label: string
  placeholder?: string
  type?: 'text' | 'password' | 'switch' | 'select'
  options?: { label: string; value: string }[]
}

const props = defineProps<{
  group: SettingKey
  title: string
  description?: string
  fields: GroupField[]
  defaults: Record<string, unknown>
}>()

const { t } = useI18n()
const form = ref<Record<string, unknown>>({ ...props.defaults })
const editMode = ref<boolean>(false)
const saving = ref<boolean>(false)
const secretSet = ref<Record<string, boolean>>({})

const displayValue = (field: GroupField) => {
  if (field.type === 'password' && secretSet.value[field.key]) return '******'
  const value = form.value[field.key]
  return value === undefined || value === null || value === ''
    ? String(t('commonUi.none'))
    : String(value)
}

async function load() {
  try {
    const group = await getSettings(props.group)
    form.value = { ...props.defaults, ...(group.value as Record<string, unknown>) }
    secretSet.value = group.secretSet ?? {}
    for (const field of props.fields) {
      if (field.type === 'password' && secretSet.value[field.key]) form.value[field.key] = ''
    }
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 403) {
      theToast.error(String(t('common.requestFailed')))
    }
  }
}

async function save() {
  if (saving.value) return
  saving.value = true
  try {
    const group = await updateSettings(props.group, form.value)
    form.value = { ...props.defaults, ...(group.value as Record<string, unknown>) }
    secretSet.value = group.secretSet ?? {}
    editMode.value = false
  } catch (error) {
    if (error instanceof ApiError && error.message) theToast.error(error.message)
    else theToast.error(String(t('common.requestFailed')))
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  void load()
})
</script>

<style scoped></style>
