<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div class="w-full px-2">
    <div class="mb-2">
      <BaseSegmented v-model="tab" :options="tabOptions" />
    </div>

    <TheGroupSetting
      v-if="tab === 'agent'"
      group="setting.agent"
      :title="t('settingManagement.agentTitle')"
      :fields="agentFields"
      :defaults="AGENT_DEFAULTS"
    />
    <TheGroupSetting
      v-else
      group="setting.embedding"
      :title="t('settingManagement.embeddingTitle')"
      :fields="embeddingFields"
      :defaults="EMBEDDING_DEFAULTS"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseSegmented from '@/components/common/BaseSegmented.vue'
import TheGroupSetting, { type GroupField } from './TheSetting/TheGroupSetting.vue'

const { t } = useI18n()
const tab = ref<'agent' | 'embedding'>('agent')

const tabOptions = computed(() => [
  { label: String(t('extensionManagement.tabAgent')), value: 'agent' },
  { label: String(t('extensionManagement.tabEmbedding')), value: 'embedding' },
])

const AGENT_DEFAULTS = {
  enabled: false,
  provider: '',
  base_url: '',
  api_key: '',
  model: '',
  system_prompt: '',
}

const agentFields: GroupField[] = [
  { key: 'enabled', label: 'settingManagement.agentEnabled', type: 'switch' },
  { key: 'provider', label: 'settingManagement.agentProvider' },
  { key: 'base_url', label: 'settingManagement.agentBaseUrl' },
  { key: 'api_key', label: 'settingManagement.agentApiKey', type: 'password' },
  { key: 'model', label: 'settingManagement.agentModel' },
  { key: 'system_prompt', label: 'settingManagement.agentSystemPrompt' },
]

const EMBEDDING_DEFAULTS = {
  enabled: false,
  provider: '',
  base_url: '',
  api_key: '',
  model: '',
  dimensions: 1536,
}

const embeddingFields: GroupField[] = [
  { key: 'enabled', label: 'settingManagement.embeddingEnabled', type: 'switch' },
  { key: 'provider', label: 'settingManagement.embeddingProvider' },
  { key: 'base_url', label: 'settingManagement.embeddingBaseUrl' },
  { key: 'api_key', label: 'settingManagement.embeddingApiKey', type: 'password' },
  { key: 'model', label: 'settingManagement.embeddingModel' },
  { key: 'dimensions', label: 'settingManagement.embeddingDimensions' },
]
</script>
