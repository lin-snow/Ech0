<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="w-full">
      <div class="flex flex-row items-center justify-between mb-4">
        <h1 class="text-[var(--color-text-primary)] font-bold text-lg">
          {{ t('accessTokenSetting.title') }}
        </h1>
        <BaseEditCapsule
          :editing="creating"
          :apply-title="t('commonUi.done')"
          :cancel-title="t('commonUi.cancel')"
          :edit-title="t('commonUi.edit')"
          :save-shortcut="false"
          :busy="submitting"
          @apply="submit"
          @toggle="toggleCreate"
        />
      </div>
    </div>

    <div v-if="!creating">
      <div v-if="credentials.length === 0" class="flex flex-col items-center justify-center mt-2">
        <span class="text-[var(--color-text-muted)]">{{ t('accessTokenSetting.empty') }}</span>
      </div>
      <div
        v-else
        class="mt-2 x-scrollbar overflow-x-auto border border-[var(--color-border-subtle)] rounded-lg"
      >
        <table class="w-full min-w-[700px] table-fixed text-sm">
          <thead>
            <tr class="bg-[var(--color-bg-muted)]/70 text-left text-[var(--color-text-muted)]">
              <th class="w-[36px] px-2 py-2 whitespace-nowrap">#</th>
              <th class="w-[150px] px-2 py-2 whitespace-nowrap">
                {{ t('accessTokenSetting.name') }}
              </th>
              <th class="px-2 py-2 whitespace-nowrap">{{ t('accessTokenSetting.scopes') }}</th>
              <th class="w-[120px] px-2 py-2 whitespace-nowrap">
                {{ t('accessTokenSetting.audience') }}
              </th>
              <th class="w-[140px] px-2 py-2 whitespace-nowrap">
                {{ t('accessTokenSetting.createdAt') }}
              </th>
              <th class="w-[140px] px-2 py-2 whitespace-nowrap">
                {{ t('accessTokenSetting.expiry') }}
              </th>
              <th class="w-[72px] px-2 py-2 text-right whitespace-nowrap">
                {{ t('commonUi.actions') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(item, index) in credentials"
              :key="item.id"
              class="border-t border-[var(--color-border-subtle)] text-[var(--color-text-secondary)]"
            >
              <td class="px-2 py-2 text-[var(--color-text-primary)]">{{ index + 1 }}</td>
              <td class="px-2 py-2 truncate">
                <span class="text-[var(--color-text-primary)] font-semibold">{{ item.name }}</span>
                <span v-if="item.kind !== 'token'" class="ml-2 text-xs text-[var(--color-text-muted)]">
                  {{ item.kind }}
                </span>
              </td>
              <td class="px-2 py-2 leading-5">
                <span v-if="item.scopes.length === 0" class="text-[var(--color-text-muted)]">—</span>
                <span v-else class="text-xs">{{ item.scopes.join(', ') }}</span>
              </td>
              <td class="px-2 py-2 text-xs">{{ item.audience || '—' }}</td>
              <td class="px-2 py-2 text-xs">{{ formatTime(item.createdAt) }}</td>
              <td class="px-2 py-2 text-xs">{{ formatTime(item.expiresAt) }}</td>
              <td class="px-2 py-2 text-right">
                <BaseButton
                  class="h-8 rounded-md px-2 text-xs"
                  :disabled="busyId === item.id"
                  :tooltip="t('accessTokenSetting.delete')"
                  @click="revoke(item)"
                >
                  {{ t('accessTokenSetting.delete') }}
                </BaseButton>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div v-else class="flex flex-col gap-3">
      <div class="flex items-center gap-2">
        <h2 class="font-semibold min-w-28 shrink-0 text-[var(--color-text-secondary)]">
          {{ t('accessTokenSetting.name') }}:
        </h2>
        <BaseInput v-model="form.name" type="text" :placeholder="t('accessTokenSetting.name')" class="w-full py-1!" />
      </div>
      <div class="flex items-center gap-2">
        <h2 class="font-semibold min-w-28 shrink-0 text-[var(--color-text-secondary)]">
          {{ t('accessTokenSetting.scopes') }}:
        </h2>
        <BaseInput
          v-model="scopesText"
          type="text"
          :placeholder="t('accessTokenSetting.scopesHint')"
          class="w-full py-1!"
        />
      </div>
      <div class="flex items-center gap-2">
        <h2 class="font-semibold min-w-28 shrink-0 text-[var(--color-text-secondary)]">
          {{ t('accessTokenSetting.audience') }}:
        </h2>
        <BaseSelect v-model="form.audience" :options="audienceOptions" class="w-fit h-8" />
      </div>
      <div class="flex items-center gap-2">
        <h2 class="font-semibold min-w-28 shrink-0 text-[var(--color-text-secondary)]">
          {{ t('accessTokenSetting.expiry') }}:
        </h2>
        <BaseInput v-model.number="form.expiresInDays" type="number" min="1" max="365" class="w-32 py-1!" />
        <span class="text-xs text-[var(--color-text-muted)]">{{ t('accessTokenSetting.days') }}</span>
      </div>

      <div
        v-if="plainToken"
        class="mt-2 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-muted)] p-3"
      >
        <p class="mb-2 text-xs text-[var(--color-text-muted)]">{{ t('accessTokenSetting.tokenOnce') }}</p>
        <code class="block break-all text-sm text-[var(--color-text-primary)]">{{ plainToken }}</code>
      </div>
    </div>
  </PanelCard>
</template>

<script setup lang="ts">
import PanelCard from '@/layout/PanelCard.vue'
import BaseInput from '@/components/common/BaseInput.vue'
import BaseSelect from '@/components/common/BaseSelect.vue'
import BaseButton from '@/components/common/BaseButton.vue'
import BaseEditCapsule from '@/components/common/BaseEditCapsule.vue'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ApiError, createToken, listCredentials, revokeCredential, type Credential } from '@/api'
import { theToast } from '@/utils/toast'
import { useBaseDialog } from '@/composables/useBaseDialog'

const { t } = useI18n()
const { openConfirm } = useBaseDialog()

const credentials = ref<Credential[]>([])
const currentId = ref<string>('')
const creating = ref<boolean>(false)
const submitting = ref<boolean>(false)
const busyId = ref<string>('')
const plainToken = ref<string>('')

const form = ref({ name: '', audience: 'public_client', expiresInDays: 30 })
const scopesText = ref<string>('')

const audienceOptions = computed(() => [
  { label: String(t('accessTokenSetting.audiencePublicClient')), value: 'public_client' },
  { label: String(t('accessTokenSetting.audienceCli')), value: 'cli' },
  { label: String(t('accessTokenSetting.audienceIntegration')), value: 'integration' },
  { label: String(t('accessTokenSetting.audienceMcpRemote')), value: 'mcp_remote' },
])

const formatTime = (value?: string) => (value ? new Date(value).toLocaleString() : '—')

const toastError = (error: unknown) => {
  if (error instanceof ApiError && error.message) theToast.error(error.message)
  else theToast.error(String(t('common.requestFailed')))
}

async function loadCredentials() {
  try {
    const page = await listCredentials()
    credentials.value = page.items
    currentId.value = page.currentId
  } catch (error) {
    toastError(error)
  }
}

const toggleCreate = () => {
  creating.value = !creating.value
  plainToken.value = ''
  if (creating.value) {
    form.value = { name: '', audience: 'public_client', expiresInDays: 30 }
    scopesText.value = ''
  }
}

async function submit() {
  if (submitting.value) return
  if (!form.value.name.trim()) {
    theToast.warning(String(t('accessTokenSetting.fillName')))
    return
  }
  submitting.value = true
  try {
    const result = await createToken({
      name: form.value.name.trim(),
      scopes: scopesText.value
        .split(',')
        .map((scope) => scope.trim())
        .filter(Boolean),
      audience: form.value.audience,
      expiresInDays: form.value.expiresInDays,
    })
    plainToken.value = result.token
    await loadCredentials()
  } catch (error) {
    toastError(error)
  } finally {
    submitting.value = false
  }
}

const revoke = (item: Credential) => {
  if (item.id === currentId.value) {
    theToast.warning(String(t('accessTokenSetting.cannotRevokeCurrent')))
    return
  }
  openConfirm({
    title: String(t('accessTokenSetting.deleteConfirmTitle')),
    description: `${String(t('accessTokenSetting.name'))}: ${item.name}`,
    onConfirm: async () => {
      busyId.value = item.id
      try {
        await revokeCredential(item.id)
        theToast.success(String(t('accessTokenSetting.deleteSuccess')))
        await loadCredentials()
      } catch (error) {
        toastError(error)
      } finally {
        busyId.value = ''
      }
    },
  })
}

onMounted(() => {
  void loadCredentials()
})
</script>

<style scoped></style>
