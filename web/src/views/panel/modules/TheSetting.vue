<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div class="w-full px-2">
    <BaseSegmented v-model="tab" :options="tabOptions" />

    <TheSystemSetting v-if="tab === 'system'" />
    <TheOAuth2Setting v-else-if="tab === 'oauth2'" />
    <ThePasskeySetting v-else-if="tab === 'passkey'" />
    <TheCaptchaSetting v-else-if="tab === 'captcha'" />
    <TheGroupSetting
      v-else-if="tab === 'comment'"
      group="setting.comment"
      :title="String(t('settingManagement.commentTitle'))"
      :fields="commentFields"
      :defaults="COMMENT_DEFAULTS"
    />
    <TheGroupSetting
      v-else-if="tab === 'agent'"
      group="setting.agent"
      :title="String(t('settingManagement.agentTitle'))"
      :fields="agentFields"
      :defaults="AGENT_DEFAULTS"
    />
    <TheGroupSetting
      v-else-if="tab === 'embedding'"
      group="setting.embedding"
      :title="String(t('settingManagement.embeddingTitle'))"
      :fields="embeddingFields"
      :defaults="EMBEDDING_DEFAULTS"
    />
    <TheGroupSetting
      v-else-if="tab === 'snapshot'"
      group="setting.snapshot"
      :title="String(t('settingManagement.snapshotTitle'))"
      :fields="snapshotFields"
      :defaults="SNAPSHOT_DEFAULTS"
    />
    <TheWebhookSetting v-else-if="tab === 'webhook'" />
    <TheUserManager v-else-if="tab === 'users'" />
    <TheAccessTokenSetting v-else />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import BaseSegmented from '@/components/common/BaseSegmented.vue'
import TheSystemSetting from './TheSetting/TheSystemSetting.vue'
import TheOAuth2Setting from './TheSetting/TheOAuth2Setting.vue'
import ThePasskeySetting from './TheSetting/ThePasskeySetting.vue'
import TheCaptchaSetting from './TheSetting/TheCaptchaSetting.vue'
import TheGroupSetting, { type GroupField } from './TheSetting/TheGroupSetting.vue'
import TheWebhookSetting from './TheSetting/TheWebhookSetting.vue'
import TheUserManager from './TheSetting/TheUserManager.vue'
import TheAccessTokenSetting from './TheSetting/TheAccessTokenSetting.vue'

const { t } = useI18n()
const route = useRoute()

type Tab =
  | 'system'
  | 'oauth2'
  | 'passkey'
  | 'captcha'
  | 'comment'
  | 'agent'
  | 'embedding'
  | 'snapshot'
  | 'webhook'
  | 'users'
  | 'accessToken'

const TABS: Tab[] = [
  'system',
  'oauth2',
  'passkey',
  'captcha',
  'comment',
  'agent',
  'embedding',
  'snapshot',
  'webhook',
  'users',
  'accessToken',
]
const initial = String(route.query.tab ?? '')
const tab = ref<Tab>(TABS.includes(initial as Tab) ? (initial as Tab) : 'system')

const TAB_LABEL_KEYS: Record<(typeof TABS)[number], string> = {
  system: 'tabSystem',
  oauth2: 'tabOAuth2',
  passkey: 'tabPasskey',
  captcha: 'tabCaptcha',
  comment: 'tabComment',
  agent: 'tabAgent',
  embedding: 'tabEmbedding',
  snapshot: 'tabSnapshot',
  webhook: 'tabWebhook',
  users: 'tabUsers',
  accessToken: 'tabAccessToken',
}

const tabOptions = computed(() =>
  TABS.map((value) => ({ label: String(t(`settingManagement.${TAB_LABEL_KEYS[value]}`)), value })),
)

const COMMENT_DEFAULTS = {
  enabled: false,
  require_approval: false,
  email_notify_enabled: false,
  smtp_host: '',
  smtp_port: 587,
  smtp_username: '',
  smtp_password: '',
  smtp_from: '',
  smtp_tls: true,
}

const AGENT_DEFAULTS = {
  enabled: false,
  provider: '',
  base_url: '',
  api_key: '',
  model: '',
  system_prompt: '',
}

const EMBEDDING_DEFAULTS = {
  enabled: false,
  provider: '',
  base_url: '',
  api_key: '',
  model: '',
  dimensions: 1536,
}

const SNAPSHOT_DEFAULTS = { enabled: false, cron: '', retention: 0, target: '' }

const commentFields: GroupField[] = [
  { key: 'enabled', label: 'settingManagement.commentEnabled', type: 'switch' },
  { key: 'require_approval', label: 'settingManagement.commentApproval', type: 'switch' },
  { key: 'email_notify_enabled', label: 'settingManagement.commentEmailNotify', type: 'switch' },
  { key: 'smtp_host', label: 'settingManagement.smtpHost' },
  { key: 'smtp_port', label: 'settingManagement.smtpPort' },
  { key: 'smtp_username', label: 'settingManagement.smtpUsername' },
  { key: 'smtp_password', label: 'settingManagement.smtpPassword', type: 'password' },
  { key: 'smtp_from', label: 'settingManagement.smtpFrom' },
  { key: 'smtp_tls', label: 'settingManagement.smtpTls', type: 'switch' },
]

const agentFields: GroupField[] = [
  { key: 'enabled', label: 'settingManagement.agentEnabled', type: 'switch' },
  { key: 'provider', label: 'settingManagement.agentProvider' },
  { key: 'base_url', label: 'settingManagement.agentBaseUrl' },
  { key: 'api_key', label: 'settingManagement.agentApiKey', type: 'password' },
  { key: 'model', label: 'settingManagement.agentModel' },
  { key: 'system_prompt', label: 'settingManagement.agentSystemPrompt' },
]

const embeddingFields: GroupField[] = [
  { key: 'enabled', label: 'settingManagement.embeddingEnabled', type: 'switch' },
  { key: 'provider', label: 'settingManagement.embeddingProvider' },
  { key: 'base_url', label: 'settingManagement.embeddingBaseUrl' },
  { key: 'api_key', label: 'settingManagement.embeddingApiKey', type: 'password' },
  { key: 'model', label: 'settingManagement.embeddingModel' },
  { key: 'dimensions', label: 'settingManagement.embeddingDimensions' },
]

const snapshotFields: GroupField[] = [
  { key: 'enabled', label: 'settingManagement.snapshotEnabled', type: 'switch' },
  { key: 'cron', label: 'settingManagement.snapshotCron' },
  { key: 'retention', label: 'settingManagement.snapshotRetention' },
  { key: 'target', label: 'settingManagement.snapshotTarget' },
]
</script>
