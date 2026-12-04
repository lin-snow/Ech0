<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="flex flex-row items-center justify-between mb-3">
      <h1 class="text-[var(--color-text-primary)] font-bold text-lg">
        {{ t('userManager.title') }}
      </h1>
      <div class="flex flex-row items-center justify-end gap-2">
        <BaseButton
          v-if="userStore.isOwner"
          class="h-8 rounded-md px-3 text-xs"
          :loading="loading"
          @click="loadUsers"
        >
          {{ t('commonUi.refresh') }}
        </BaseButton>
      </div>
    </div>

    <div v-if="loading" class="flex justify-center py-4">
      <TheLoadingIndicator :label="t('userManager.loading')" />
    </div>

    <div v-else>
      <div v-if="users.length === 0" class="flex flex-col items-center justify-center mt-2">
        <span class="text-[var(--color-text-muted)]">{{ t('userManager.empty') }}</span>
      </div>

      <div
        v-else
        class="mt-2 x-scrollbar overflow-x-auto border border-[var(--color-border-subtle)] rounded-lg"
      >
        <table class="w-full min-w-[700px] table-fixed text-sm">
          <thead>
            <tr class="bg-[var(--color-bg-muted)]/70 text-left text-[var(--color-text-muted)]">
              <th class="w-[36px] px-2 py-2 whitespace-nowrap">#</th>
              <th class="w-[120px] px-2 py-2 whitespace-nowrap">
                {{ t('userManager.username') }}
              </th>
              <th class="px-2 py-2 whitespace-nowrap">{{ t('userManager.email') }}</th>
              <th class="w-[120px] px-2 py-2 whitespace-nowrap">{{ t('userManager.role') }}</th>
              <th class="w-[104px] px-2 py-2 text-center whitespace-nowrap">
                {{ t('userManager.status') }}
              </th>
              <th class="w-[96px] px-2 py-2 text-right whitespace-nowrap">
                {{ t('commonUi.actions') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(user, index) in users"
              :key="user.id"
              class="border-t border-[var(--color-border-subtle)] text-[var(--color-text-secondary)]"
            >
              <td class="px-2 py-2 text-[var(--color-text-primary)]">{{ index + 1 }}</td>
              <td class="px-2 py-2 text-[var(--color-text-primary)] font-semibold truncate">
                {{ user.username }}
              </td>
              <td class="px-2 py-2 text-[var(--color-text-muted)] truncate">
                {{ user.email || '—' }}
              </td>
              <td class="px-2 py-2">
                <span class="text-xs">
                  {{
                    user.role === 'owner'
                      ? t('userManager.roleOwner')
                      : user.role === 'admin'
                        ? t('userManager.roleAdmin')
                        : t('userManager.roleMember')
                  }}
                </span>
              </td>
              <td class="px-2 py-2 text-center">
                <BaseSwitch
                  :model-value="user.status === 'active'"
                  :disabled="user.role === 'owner' || busyId === user.id"
                  :title="
                    user.status === 'active' ? t('userManager.disableUser') : t('userManager.enableUser')
                  "
                  @update:model-value="(active) => handleUpdateUserStatus(user, active)"
                >
                  <span class="text-xs text-[var(--color-text-muted)]">
                    {{
                      user.status === 'active'
                        ? t('userManager.statusActive')
                        : t('userManager.statusDisabled')
                    }}
                  </span>
                </BaseSwitch>
              </td>
              <td class="px-2 py-2 text-right">
                <div class="flex items-center justify-end gap-1">
                  <BaseButton
                    v-if="canPromote(user)"
                    class="h-8 rounded-md px-2 text-xs"
                    :disabled="busyId === user.id"
                    :tooltip="t('userManager.makeAdmin')"
                    @click="handleUpdateRole(user, 'admin')"
                  >
                    {{ t('userManager.makeAdmin') }}
                  </BaseButton>
                  <BaseButton
                    v-else-if="canDemote(user)"
                    class="h-8 rounded-md px-2 text-xs"
                    :disabled="busyId === user.id"
                    :tooltip="t('userManager.makeMember')"
                    @click="handleUpdateRole(user, 'member')"
                  >
                    {{ t('userManager.makeMember') }}
                  </BaseButton>
                  <BaseButton
                    v-if="userStore.isOwner && user.role !== 'owner'"
                    class="h-8 rounded-md px-2 text-xs"
                    :disabled="busyId === user.id"
                    :tooltip="t('userManager.transferOwnership')"
                    @click="handleTransferOwnership(user)"
                  >
                    {{ t('userManager.transferOwnership') }}
                  </BaseButton>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </PanelCard>
</template>

<script setup lang="ts">
import PanelCard from '@/layout/PanelCard.vue'
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseButton from '@/components/common/BaseButton.vue'
import TheLoadingIndicator from '@/components/common/TheLoadingIndicator.vue'
import BaseSwitch from '@/components/common/BaseSwitch.vue'
import { theToast } from '@/utils/toast'
import { useBaseDialog } from '@/composables/useBaseDialog'
import {
  ApiError,
  listUsers,
  transferOwnership,
  updateUserRole,
  updateUserStatus,
  type User,
} from '@/api'
import { useUserStore } from '@/stores'

const { openConfirm } = useBaseDialog()
const { t } = useI18n()
const userStore = useUserStore()

const loading = ref<boolean>(true)
const busyId = ref<string>('')
const users = ref<User[]>([])
const nextPageToken = ref<string>('')

const toastError = (error: unknown) => {
  if (error instanceof ApiError && error.message) theToast.error(error.message)
  else theToast.error(String(t('common.requestFailed')))
}

const loadUsers = async () => {
  loading.value = true
  try {
    const page = await listUsers({ pageSize: 200 })
    users.value = page.items
    nextPageToken.value = page.nextPageToken ?? ''
  } catch (error) {
    toastError(error)
  } finally {
    loading.value = false
  }
}

const handleUpdateUserStatus = async (user: User, active: boolean) => {
  if (active === (user.status === 'active')) return
  busyId.value = user.id
  try {
    await updateUserStatus(user.id, {
      status: active ? 'active' : 'disabled',
      expectedVersion: user.version || undefined,
    })
    await loadUsers()
  } catch (error) {
    toastError(error)
  } finally {
    busyId.value = ''
  }
}

const canPromote = (user: User) => user.role === 'member' && userStore.isAdmin
const canDemote = (user: User) => user.role === 'admin' && userStore.isOwner

const handleUpdateRole = async (user: User, role: 'admin' | 'member') => {
  busyId.value = user.id
  try {
    await updateUserRole(user.id, { role, expectedVersion: user.version || undefined })
    await loadUsers()
  } catch (error) {
    toastError(error)
  } finally {
    busyId.value = ''
  }
}

const handleTransferOwnership = (user: User) => {
  openConfirm({
    title: String(t('userManager.transferConfirmTitle')),
    description: String(t('userManager.transferConfirmDesc', { username: user.username })),
    requireText: user.username,
    requireTextHint: String(t('userManager.transferConfirmHint', { username: user.username })),
    onConfirm: async () => {
      busyId.value = user.id
      try {
        await transferOwnership(user.id)
        await userStore.refresh()
        await loadUsers()
      } catch (error) {
        toastError(error)
      } finally {
        busyId.value = ''
      }
    },
  })
}

onMounted(() => {
  void loadUsers()
})
</script>

<style scoped></style>
