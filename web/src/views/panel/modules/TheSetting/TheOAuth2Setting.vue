<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="w-full">
      <div class="flex flex-row items-center justify-between mb-3">
        <h1 class="text-[var(--color-text-primary)] font-bold text-lg">
          {{ t('oauth2Setting.title') }}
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

      <div class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]">
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('oauth2Setting.enableOAuth2') }}:</h2>
        <BaseSwitch v-model="form.enabled" :disabled="!editMode" />
      </div>

      <div class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]">
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('oauth2Setting.provider') }}:</h2>
        <BaseSelect
          v-model="form.provider"
          :options="providerOptions"
          :disabled="!editMode"
          class="w-fit h-8"
        />
      </div>

      <div
        v-for="field in textFields"
        :key="field.key"
        class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]"
      >
        <h2 class="font-semibold min-w-30 shrink-0">{{ t(field.label) }}:</h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate" v-tooltip="valueOf(field.key)">
          {{ valueOf(field.key) || t('commonUi.none') }}
        </span>
        <BaseInput
          v-else
          v-model="form[field.key]"
          :type="field.secret ? 'password' : 'text'"
          :placeholder="t(field.placeholder)"
          class="w-full py-1!"
        />
      </div>

      <div class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]">
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('oauth2Setting.scopes') }}:</h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate">{{ scopesText || t('commonUi.none') }}</span>
        <BaseInput
          v-else
          v-model="scopesText"
          type="text"
          :placeholder="t('oauth2Setting.scopesPlaceholder')"
          class="w-full py-1!"
        />
      </div>

      <div class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]">
        <h2 class="font-semibold min-w-30 shrink-0">{{ t('oauth2Setting.enableOidc') }}:</h2>
        <BaseSwitch v-model="form.is_oidc" :disabled="!editMode" />
      </div>

      <div
        v-for="field in oidcFields"
        :key="field.key"
        class="flex flex-row items-center gap-2 min-h-10 py-1 text-[var(--color-text-secondary)]"
      >
        <h2 class="font-semibold min-w-30 shrink-0">{{ t(field.label) }}:</h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate">{{ form[field.key] || t('commonUi.none') }}</span>
        <BaseInput
          v-else
          v-model="form[field.key]"
          type="text"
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
import BaseSelect from '@/components/common/BaseSelect.vue'
import BaseEditCapsule from '@/components/common/BaseEditCapsule.vue'
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiError, getSettings, updateSettings, type OAuth2Settings } from '@/api'
import { theToast } from '@/utils/toast'

type TextKey =
  | 'client_id'
  | 'client_secret'
  | 'redirect_url'
  | 'auth_url'
  | 'token_url'
  | 'userinfo_url'

const { t } = useI18n()

const DEFAULT_OAUTH2_SETTINGS: OAuth2Settings = {
  enabled: false,
  provider: '',
  client_id: '',
  client_secret: '',
  auth_url: '',
  token_url: '',
  userinfo_url: '',
  redirect_url: '',
  scopes: [],
  is_oidc: false,
  issuer: '',
  jwks_url: '',
}

const form = ref<OAuth2Settings>({ ...DEFAULT_OAUTH2_SETTINGS, scopes: [] })
const scopesText = ref<string>('')
const editMode = ref<boolean>(false)
const saving = ref<boolean>(false)
const hasSecret = ref<boolean>(false)

const providerOptions = [
  { label: 'GitHub', value: 'github' },
  { label: 'Google', value: 'google' },
  { label: 'QQ', value: 'qq' },
  { label: String(t('oauth2Setting.customTemplate')), value: 'custom' },
]

const textFields: { key: TextKey; label: string; placeholder: string; secret?: boolean }[] = [
  { key: 'client_id', label: 'oauth2Setting.clientId', placeholder: 'oauth2Setting.clientIdPlaceholder' },
  {
    key: 'client_secret',
    label: 'oauth2Setting.clientSecret',
    placeholder: 'oauth2Setting.clientSecretPlaceholder',
    secret: true,
  },
  { key: 'redirect_url', label: 'oauth2Setting.callbackUrl', placeholder: 'oauth2Setting.callbackPlaceholder' },
  { key: 'auth_url', label: 'oauth2Setting.authUrl', placeholder: 'oauth2Setting.authUrlPlaceholder' },
  { key: 'token_url', label: 'oauth2Setting.tokenUrl', placeholder: 'oauth2Setting.tokenUrlPlaceholder' },
  { key: 'userinfo_url', label: 'oauth2Setting.userInfoUrl', placeholder: 'oauth2Setting.userInfoUrlPlaceholder' },
]

const oidcFields: { key: 'issuer' | 'jwks_url'; label: string; placeholder: string }[] = [
  { key: 'issuer', label: 'oauth2Setting.issuer', placeholder: 'oauth2Setting.issuerPlaceholder' },
  { key: 'jwks_url', label: 'oauth2Setting.jwksUrl', placeholder: 'oauth2Setting.jwksPlaceholder' },
]

const valueOf = (key: TextKey) => {
  if (key === 'client_secret' && hasSecret.value) return '******'
  return String(form.value[key] ?? '')
}

async function loadOAuth2Settings() {
  try {
    const group = await getSettings('setting.auth.oauth2')
    form.value = {
      ...DEFAULT_OAUTH2_SETTINGS,
      ...(group.value as Partial<OAuth2Settings>),
      scopes: (group.value as Partial<OAuth2Settings>).scopes ?? [],
    }
    hasSecret.value = Boolean(group.secretSet?.client_secret)
    if (hasSecret.value) form.value.client_secret = ''
    scopesText.value = form.value.scopes.join(', ')
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 403) {
      theToast.error(String(t('common.requestFailed')))
    }
  }
}

async function save() {
  if (saving.value) return
  const scopes = scopesText.value
    .split(',')
    .map((scope) => scope.trim())
    .filter(Boolean)
  saving.value = true
  try {
    const group = await updateSettings('setting.auth.oauth2', { ...form.value, scopes })
    form.value = {
      ...DEFAULT_OAUTH2_SETTINGS,
      ...(group.value as Partial<OAuth2Settings>),
      scopes: (group.value as Partial<OAuth2Settings>).scopes ?? [],
    }
    hasSecret.value = Boolean(group.secretSet?.client_secret)
    if (hasSecret.value) form.value.client_secret = ''
    scopesText.value = form.value.scopes.join(', ')
    editMode.value = false
  } catch (error) {
    if (error instanceof ApiError && error.message) theToast.error(error.message)
    else theToast.error(String(t('common.requestFailed')))
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  void loadOAuth2Settings()
})
</script>

<style scoped></style>
