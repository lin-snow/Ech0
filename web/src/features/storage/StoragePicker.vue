<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div class="flex items-center gap-2">
    <BaseSelect
      :model-value="modelValue"
      :options="options"
      :label="t('storagePicker.label')"
      :placeholder="t('storagePicker.choose')"
      :disabled="loading || options.length === 0"
      :empty-text="t('storagePicker.empty')"
      class="min-w-44"
      @update:model-value="onSelect"
    />
    <span v-if="!loading && options.length === 0" class="text-xs text-[var(--color-text-muted)]">
      {{ unavailableText }}
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseSelect from '@/components/common/BaseSelect.vue'
import { ApiError, listUploadStorages, type StorageMount } from '@/api'
import { theToast } from '@/utils/toast'

const props = withDefaults(
  defineProps<{
    modelValue?: string
  }>(),
  { modelValue: '' },
)
const emit = defineEmits<{ (e: 'update:modelValue', value: string): void }>()

const { t } = useI18n()
const mounts = ref<StorageMount[]>([])
const loading = ref(false)

const typeLabel = (mount: StorageMount) => {
  const key = `storagePage.type.${mount.type}`
  const translated = String(t(key))
  return translated === key ? mount.type : translated
}

const unavailableText = computed(() => String(t('storagePicker.unavailable')))

const options = computed(() =>
  mounts.value.map((mount) => ({
    label: mount.label || `${typeLabel(mount)} (${mount.id})`,
    value: mount.id,
  })),
)

const onSelect = (value: string | number | boolean | null | undefined) => {
  emit('update:modelValue', value == null ? '' : String(value))
}

watch(
  options,
  (list) => {
    if (props.modelValue && !list.some((option) => option.value === props.modelValue)) {
      emit('update:modelValue', '')
    }
  },
  { immediate: true },
)

onMounted(async () => {
  loading.value = true
  try {
    mounts.value = await listUploadStorages()
  } catch (error) {
    // Anonymous visitors have no upload menu; an empty picker is enough.
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) return
    theToast.error(String(t('storagePicker.loadFailed')))
  } finally {
    loading.value = false
  }
})
</script>
