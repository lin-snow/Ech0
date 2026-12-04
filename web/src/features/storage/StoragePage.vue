<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div class="w-full px-2">
    <div class="mb-2">
      <BaseSegmented v-model="tab" :options="tabOptions" />
    </div>
    <StorageMounts v-if="tab === 'mounts'" />
    <StorageFiles v-else-if="tab === 'files'" />
    <StorageS3Form v-else />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseSegmented from '@/components/common/BaseSegmented.vue'
import StorageMounts from './StorageMounts.vue'
import StorageFiles from './StorageFiles.vue'
import StorageS3Form from './StorageS3Form.vue'

const { t } = useI18n()
type Tab = 'mounts' | 'files' | 's3'
const tab = ref<Tab>('mounts')
const tabOptions = computed(() => [
  { label: String(t('storagePage.tabMounts')), value: 'mounts' },
  { label: String(t('storagePage.tabFiles')), value: 'files' },
  { label: String(t('storagePage.tabSetting')), value: 's3' },
])
</script>
