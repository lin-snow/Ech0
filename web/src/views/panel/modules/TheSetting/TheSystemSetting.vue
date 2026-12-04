<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <PanelCard>
    <div class="w-full">
      <div class="flex flex-row items-center justify-between mb-3">
        <h1 class="text-[var(--color-text-primary)] font-bold text-lg">
          {{ t('systemSetting.title') }}
        </h1>
        <div class="flex flex-row items-center justify-end">
          <BaseEditCapsule
            :editing="editMode"
            :apply-title="t('commonUi.apply')"
            :cancel-title="t('commonUi.cancel')"
            :edit-title="t('commonUi.edit')"
            :busy="saving"
            @apply="handleUpdateSystemSetting"
            @toggle="editMode = !editMode"
          />
        </div>
      </div>
      <div class="flex justify-start items-center mb-4">
        <div class="w-28 sm:w-23">
          <img
            :src="systemLogoSrc"
            :alt="t('systemSetting.logoAlt')"
            loading="lazy"
            decoding="async"
            class="w-12 h-12 rounded-full ml-2 mr-9 ring-1 ring-[var(--color-border-subtle)] shadow-[var(--shadow-sm)]"
          />
        </div>
        <div>
          <input
            id="file-input"
            class="hidden"
            type="file"
            accept="image/*"
            ref="fileInput"
            @change="handleUploadImage"
          />
          <BaseButton
            v-if="editMode"
            class="rounded-md text-center w-auto text-align-center h-8 md:ml-5"
            @click="handTriggerUpload"
          >
            {{ t('systemSetting.changeLogo') }}
          </BaseButton>
          <StoragePicker v-if="editMode" v-model="storageId" class="mt-2 md:ml-5" />
        </div>
      </div>

      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 mb-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5">
          {{ t('systemSetting.siteTitle') }}:
        </h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate" v-tooltip="form.site_title">{{
          form.site_title.length === 0 ? t('commonUi.none') : form.site_title
        }}</span>
        <BaseInput
          v-else
          v-model="form.site_title"
          type="text"
          :placeholder="t('systemSetting.siteTitlePlaceholder')"
          class="w-full py-1!"
        />
      </div>
      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 mb-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5">
          {{ t('systemSetting.serverName') }}:
        </h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate" v-tooltip="form.server_name">{{
          form.server_name.length === 0 ? t('commonUi.none') : form.server_name
        }}</span>
        <BaseInput
          v-else
          v-model="form.server_name"
          type="text"
          :placeholder="t('systemSetting.serverNamePlaceholder')"
          class="w-full py-1!"
        />
      </div>
      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 mb-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5">
          {{ t('systemSetting.serverUrl') }}:
        </h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate" v-tooltip="form.server_url">{{
          form.server_name.length === 0 ? t('commonUi.none') : form.server_url
        }}</span>
        <BaseInput
          v-else
          v-model="form.server_url"
          type="text"
          :placeholder="t('systemSetting.serverUrlPlaceholder')"
          class="w-full py-1!"
        />
      </div>
      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 mb-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5">
          {{ t('systemSetting.footerContent') }}:
        </h2>
        <span
          v-if="!editMode"
          class="flex-1 min-w-0 truncate inline-block align-middle"
          v-tooltip="form.footer"
          style="vertical-align: middle"
        >
          {{ form.footer.length === 0 ? t('commonUi.none') : form.footer }}
        </span>
        <BaseInput
          v-else
          v-model="form.footer"
          type="text"
          :placeholder="t('systemSetting.footerContentPlaceholder')"
          class="w-full py-1!"
        />
      </div>
      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 mb-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5">
          {{ t('systemSetting.metingApi') }}:
        </h2>
        <span
          v-if="!editMode"
          class="flex-1 min-w-0 truncate inline-block align-middle"
          v-tooltip="form.meting_api"
          style="vertical-align: middle"
        >
          {{ form.meting_api.length === 0 ? t('commonUi.none') : form.meting_api }}
        </span>
        <BaseInput
          v-else
          v-model="form.meting_api"
          type="text"
          :placeholder="t('systemSetting.metingApiPlaceholder')"
          class="w-full py-1!"
        />
      </div>
      <div class="flex flex-row justify-start text-[var(--color-text-secondary)] gap-2 mb-1">
        <h2 class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5">
          {{ t('systemSetting.customCss') }}:
        </h2>
        <span
          v-if="!editMode"
          class="flex-1 min-w-0 truncate inline-block align-middle"
          v-tooltip="form.custom_css"
          style="vertical-align: middle"
          >{{ form.custom_css?.length === 0 ? t('commonUi.none') : '******' }}</span
        >
        <BaseTextArea
          v-else
          v-model="form.custom_css"
          type="text"
          :placeholder="t('systemSetting.customCssPlaceholder')"
          class="w-full py-1!"
        />
      </div>
      <div class="flex flex-row justify-start text-[var(--color-text-secondary)] gap-2 mb-1">
        <h2 class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5">
          {{ t('systemSetting.customJs') }}:
        </h2>
        <span
          v-if="!editMode"
          class="flex-1 min-w-0 truncate inline-block align-middle"
          v-tooltip="form.custom_js"
          style="vertical-align: middle"
          >{{ form.custom_js?.length === 0 ? t('commonUi.none') : '******' }}</span
        >
        <BaseTextArea
          v-else
          v-model="form.custom_js"
          type="text"
          :placeholder="t('systemSetting.customJsPlaceholder')"
          class="w-full py-1!"
        />
      </div>
      <div class="flex flex-row justify-start text-[var(--color-text-secondary)] gap-2 mb-1">
        <h2
          v-tooltip="t('systemSetting.privacyPolicyHint')"
          class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5"
        >
          {{ t('systemSetting.privacyPolicy') }}:
        </h2>
        <div class="flex-1 min-w-0">
          <span v-if="!editMode" class="block truncate" v-tooltip="form.privacy_policy">{{
            privacyPolicyPreview || t('commonUi.none')
          }}</span>
          <MarkdownEditor
            v-else
            v-model="form.privacy_policy"
            :placeholder="t('systemSetting.privacyPolicyPlaceholder')"
            class="w-full"
          />
          <BaseSwitch
            v-model="form.show_privacy_footer"
            :disabled="!editMode"
            class="mt-2 -ml-2 text-xs"
          >
            {{ t('systemSetting.showPrivacyFooter') }}
          </BaseSwitch>
        </div>
      </div>
      <div
        class="flex flex-row items-center justify-start text-[var(--color-text-secondary)] gap-2 mb-1"
      >
        <h2 class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5">
          {{ t('systemSetting.defaultLocale') }}:
        </h2>
        <span v-if="!editMode" class="flex-1 min-w-0 truncate">
          {{ localeLabel }}
        </span>
        <BaseSelect v-else v-model="form.locale" :options="localeOptions" class="w-fit h-8" />
      </div>
      <div class="flex flex-row items-center justify-start text-[var(--color-text-secondary)]">
        <h2 class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5">
          {{ t('systemSetting.allowRegister') }}:
        </h2>
        <BaseSwitch v-model="form.allow_register" :disabled="!editMode" />
      </div>
      <div class="flex flex-row items-center justify-start text-[var(--color-text-secondary)]">
        <h2
          v-tooltip="t('systemSetting.agentDiscoveryHint')"
          class="font-semibold min-w-28 md:min-w-32 shrink-0 break-words leading-5"
        >
          {{ t('systemSetting.agentDiscovery') }}:
        </h2>
        <BaseSwitch v-model="form.enable_agent_discovery" :disabled="!editMode" />
      </div>
    </div>
  </PanelCard>
</template>

<script setup lang="ts">
import PanelCard from '@/layout/PanelCard.vue'
import BaseInput from '@/components/common/BaseInput.vue'
import BaseSwitch from '@/components/common/BaseSwitch.vue'
import BaseSelect from '@/components/common/BaseSelect.vue'
import BaseButton from '@/components/common/BaseButton.vue'
import BaseTextArea from '@/components/common/BaseTextArea.vue'
import BaseEditCapsule from '@/components/common/BaseEditCapsule.vue'
import { MarkdownEditor } from '@/editor'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ApiError,
  fileContentURL,
  getSettings,
  updateSettings,
  uploadFiles,
  type SystemSettings,
} from '@/api'
import { theToast } from '@/utils/toast'
import StoragePicker from '@/features/storage/StoragePicker.vue'
import { useSettingStore } from '@/stores'
import { LOCALE_ENDONYMS, LOCALE_OPTIONS, type AppLocale } from '@/locales'

const DEFAULT_SYSTEM_SETTINGS: SystemSettings = {
  site_title: 'Ech0',
  server_name: 'Ech0',
  server_url: '',
  logo_file_id: '',
  allow_register: true,
  locale: 'zh-CN',
  icp: '',
  footer: '',
  meting_api: '',
  custom_css: '',
  custom_js: '',
  privacy_policy: '',
  show_privacy_footer: true,
  enable_agent_discovery: true,
}

const settingStore = useSettingStore()
const { t } = useI18n()

const form = ref<SystemSettings>({ ...DEFAULT_SYSTEM_SETTINGS })
const editMode = ref<boolean>(false)
const saving = ref<boolean>(false)
const uploadingLogo = ref<boolean>(false)
const storageId = ref('')
const revision = ref<string>('')

const systemLogoSrc = computed(() =>
  form.value.logo_file_id ? fileContentURL(form.value.logo_file_id) : '/Ech0.svg',
)
// View mode shows a readable line, not raw Markdown syntax.
const privacyPolicyPreview = computed(() =>
  (form.value.privacy_policy ?? '')
    .replace(/^#{1,6}\s+/gm, '')
    .replace(/^[-*+]\s+/gm, '')
    .replace(/[*_`>~]/g, '')
    .replace(/\s+/g, ' ')
    .trim(),
)
const localeOptions = LOCALE_OPTIONS
const localeLabel = computed(
  () => LOCALE_ENDONYMS[form.value.locale as AppLocale] || LOCALE_ENDONYMS['zh-CN'],
)

async function loadSystemSettings() {
  const group = await getSettings('setting.system').catch((error) => {
    if (!(error instanceof ApiError) || error.status !== 403) {
      theToast.error(String(t('common.requestFailed')))
    }
    return null
  })
  if (!group) return
  revision.value = group.revision
  form.value = { ...DEFAULT_SYSTEM_SETTINGS, ...(group.value as Partial<SystemSettings>) }
}

const handleUpdateSystemSetting = async () => {
  if (saving.value) return
  saving.value = true
  try {
    const group = await updateSettings('setting.system', form.value)
    revision.value = group.revision
    form.value = { ...DEFAULT_SYSTEM_SETTINGS, ...(group.value as Partial<SystemSettings>) }
    await settingStore.init()
    editMode.value = false
  } catch (error) {
    if (error instanceof ApiError && error.message) theToast.error(error.message)
    else theToast.error(String(t('common.requestFailed')))
  } finally {
    saving.value = false
  }
}

const fileInput = ref<HTMLInputElement | null>(null)
const handTriggerUpload = () => {
  fileInput.value?.click()
}

const handleUploadImage = async (event: Event) => {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  if (!file) return

  if (!storageId.value) {
    theToast.error(String(t('storagePicker.choose')))
    target.value = ''
    return
  }
  uploadingLogo.value = true
  const uploaded = await theToast
    .promise(uploadFiles([file], { storageId: storageId.value }), {
      loading: String(t('systemSetting.logoUploading')),
      success: String(t('systemSetting.logoUploadSuccess')),
      error: String(t('systemSetting.uploadFailed')),
    })
    .catch(() => null)
    .finally(() => {
      uploadingLogo.value = false
      target.value = ''
    })

  const logo = uploaded?.[0]
  if (logo) form.value.logo_file_id = logo.id
}

onMounted(() => {
  void loadSystemSettings()
})
</script>
