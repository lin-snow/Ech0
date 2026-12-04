// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  ApiError,
  createEcho,
  createTag,
  getEcho,
  updateEcho as updateEchoRequest,
  type Echo,
  type Ech0File,
  type EchoDraft,
} from '@/api'
import { theToast } from '@/utils/toast'
import { Mode, ExtensionType, ImageLayout, VideoLayout, AudioLayout } from '@/enums/enums'
import { FILE_CATEGORY } from '@/constants/file'
import {
  HOME_TIMELINE_ANCHOR_KEY,
  HOME_TIMELINE_CURSORS_KEY,
  HOME_TIMELINE_PAGE_KEY,
} from '@/utils/timeline'
import { useEchoStore, useSettingStore } from '@/stores'
import { getEchoFiles } from '@/utils/echo'
import { i18n } from '@/locales'
import router from '@/router'
import { useExtensionModule } from './useExtensionModule'
import { useFilesModule } from './useFilesModule'
import { useDraftModule } from './useDraftModule'
import type { EditorEchoDraft, EditorSession, Translate } from './types'

export const useEditorStore = defineStore('editorStore', () => {
  const echoStore = useEchoStore()
  const settingStore = useSettingStore()
  const t: Translate = (key, params) => String(i18n.global.t(key, params || {}))

  const ShowEditor = ref<boolean>(true)
  const currentMode = ref<Mode>(Mode.ECH0)
  const isSubmitting = ref<boolean>(false)
  const session = ref<EditorSession>({ kind: 'compose' })
  const isUpdateMode = computed(() => session.value.kind === 'update')
  const updateEcho = computed(() => (session.value.kind === 'update' ? session.value.echo : null))

  const echoToAdd = ref<EditorEchoDraft>({
    content: '',
    visibility: 'public',
    layout: ImageLayout.WATERFALL,
  })
  const tagToAdd = ref<string[]>([])

  const hasContent = computed(() => !!echoToAdd.value.content?.trim())

  /** The compose form keeps a single private switch; protected stays server-side. */
  const isPrivate = computed({
    get: () => echoToAdd.value.visibility === 'private',
    set: (value: boolean) => {
      echoToAdd.value.visibility = value ? 'private' : 'public'
    },
  })

  const extension = useExtensionModule({
    t,
    metingApi: () => settingStore.SystemSetting.metingApi,
  })
  const files = useFilesModule({ t })
  const draft = useDraftModule({
    echoToAdd,
    filesToAdd: files.filesToAdd,
    websiteToAdd: extension.websiteToAdd,
    videoURL: extension.videoURL,
    musicURL: extension.musicURL,
    githubRepo: extension.githubRepo,
    extensionToAdd: extension.extensionToAdd,
    locationToAdd: extension.locationToAdd,
    tweetToAdd: extension.tweetToAdd,
    tagToAdd,
    isUpdateMode,
    setFilesToAdd: files.setFilesToAdd,
    t,
  })

  draft.initDraftWatchers()

  const resetHomeTimelineState = () => {
    echoStore.searchValue = ''
    echoStore.filteredTag = null
    echoStore.isFilteringMode = false
    if (typeof window !== 'undefined') {
      sessionStorage.removeItem(HOME_TIMELINE_ANCHOR_KEY)
      sessionStorage.removeItem(HOME_TIMELINE_PAGE_KEY)
      sessionStorage.removeItem(HOME_TIMELINE_CURSORS_KEY)
    }
  }

  const jumpToHomeTimeline = () => {
    void router.push({ name: 'home' }).catch(() => undefined)
  }

  const backToTimelineTab = () => {
    const query = { ...router.currentRoute.value.query }
    delete query.tab
    void router.push({ name: 'home', query }).catch(() => undefined)
  }

  const setMode = (mode: Mode) => {
    currentMode.value = mode
  }

  const toggleMode = () => {
    if (currentMode.value === Mode.ECH0) setMode(Mode.Panel)
    else if (currentMode.value === Mode.EXTEN) setMode(Mode.Panel)
    else setMode(Mode.ECH0)
  }

  const clearEditor = () => {
    echoToAdd.value = {
      content: '',
      visibility: 'public',
      layout: ImageLayout.WATERFALL,
    }
    files.resetFilesState()
    extension.resetExtensionState()
    tagToAdd.value = []
    draft.clearLocalDraft()
  }

  const handleUppyUploaded = (uploadedFiles: Ech0File[]) => {
    files.setUploadedFiles(uploadedFiles)
  }

  const buildEchoFiles = () =>
    files.filesToAdd.value.map((file, index) => ({ fileId: file.id, position: index }))

  const resolveTagIds = async (names: string[]): Promise<string[]> => {
    const ids: string[] = []
    for (const raw of names) {
      const name = raw.trim()
      if (!name) continue
      const existing = echoStore.tagList.find((tag) => tag.name === name)
      if (existing) {
        ids.push(existing.id)
        continue
      }
      try {
        const created = await createTag(name)
        ids.push(created.id)
      } catch (error) {
        // A concurrent post may have created it first; refresh and reuse.
        await echoStore.getTags().catch(() => undefined)
        const now = echoStore.tagList.find((tag) => tag.name === name)
        if (now) ids.push(now.id)
        else throw error
      }
    }
    return [...new Set(ids)]
  }

  const buildEchoDraft = async (): Promise<EchoDraft> => {
    const mediaCategory = files.mediaCategory.value
    let layout = echoToAdd.value.layout
    if (mediaCategory === FILE_CATEGORY.VIDEO) {
      layout = VideoLayout.DEFAULT
    } else if (mediaCategory === FILE_CATEGORY.AUDIO) {
      layout = AudioLayout.DEFAULT
    } else if (!Object.values(ImageLayout).includes(layout as ImageLayout)) {
      layout = ImageLayout.WATERFALL
    }

    return {
      content: echoToAdd.value.content,
      echoFiles: buildEchoFiles(),
      visibility: echoToAdd.value.visibility,
      layout,
      extension: extension.payload.value,
      tagIds: await resolveTagIds(tagToAdd.value),
    }
  }

  const isEchoDraftEmpty = (payload: EchoDraft) =>
    !payload.content?.trim() &&
    (payload.echoFiles?.length ?? 0) === 0 &&
    !payload.extension

  const toastError = (error: unknown, fallbackKey: string) => {
    if (error instanceof ApiError && error.message) theToast.error(error.message)
    else theToast.error(t(fallbackKey))
  }

  const handleAddOrUpdateEcho = async (justSyncFiles = false) => {
    if (isSubmitting.value) return
    if (files.fileUploading.value) {
      theToast.error(t('editor.fileUploadingWait'))
      return
    }
    if (!extension.checkEchoExtension() && !justSyncFiles) return

    const payload = await buildEchoDraft()
    if (isEchoDraftEmpty(payload) && !justSyncFiles) {
      theToast.error(t(isUpdateMode.value ? 'editor.updateEchoEmpty' : 'editor.addEchoEmpty'))
      return
    }

    isSubmitting.value = true
    try {
      if (!isUpdateMode.value) {
        await createEcho(payload)
        resetHomeTimelineState()
        clearEditor()
        void echoStore.refreshEchos()
        setMode(Mode.ECH0)
        void echoStore.getTags()
        jumpToHomeTimeline()
        theToast.success(t('editor.publishSuccess'))
        return
      }

      const target = updateEcho.value
      if (!target) {
        theToast.error(t('editor.noEchoToUpdate'))
        return
      }

      const updated = await updateEchoRequest(target.id, payload, target.version)
      echoStore.replaceEcho(updated)
      if (justSyncFiles) {
        theToast.success(t('editor.updateSuccessWithSync'))
        return
      }

      clearEditor()
      session.value = { kind: 'compose' }
      setMode(Mode.ECH0)
      void echoStore.getTags()
      backToTimelineTab()
      theToast.success(t('editor.updateSuccess'))
    } catch (error) {
      toastError(error, isUpdateMode.value ? 'editor.updateFailed' : 'editor.publishFailed')
    } finally {
      isSubmitting.value = false
    }
  }

  const handleAddOrUpdate = () => {
    void handleAddOrUpdateEcho(false)
  }

  const seedUpdateDraft = (echo: Echo) => {
    echoToAdd.value.content = echo.content || ''

    files.setFilesToAdd(
      getEchoFiles(echo).map((file) => ({
        id: file.id,
        kind: file.kind === 'linked' ? 'linked' : 'managed',
        name: file.name,
        size: file.size,
        contentType: file.contentType,
        url: file.url || '',
        etag: '',
        createdAt: '',
      })),
    )

    const echoExtension = echo.extension
    if (echoExtension) {
      extension.extensionToAdd.value.extension_type = echoExtension.type
      switch (echoExtension.type) {
        case ExtensionType.MUSIC:
          extension.extensionToAdd.value.extension = echoExtension.payload.url
          break
        case ExtensionType.VIDEO:
          extension.extensionToAdd.value.extension = echoExtension.payload.videoId
          extension.videoURL.value = echoExtension.payload.videoId
          break
        case ExtensionType.GITHUBPROJ:
          extension.extensionToAdd.value.extension = echoExtension.payload.repoUrl
          break
        case ExtensionType.WEBSITE:
          extension.websiteToAdd.value.title = echoExtension.payload.title
          extension.websiteToAdd.value.site = echoExtension.payload.site
          break
        case ExtensionType.LOCATION:
          extension.locationToAdd.value = {
            latitude: echoExtension.payload.latitude,
            longitude: echoExtension.payload.longitude,
            placeholder: echoExtension.payload.placeholder,
          }
          extension.extensionToAdd.value.extension = `${echoExtension.payload.latitude},${echoExtension.payload.longitude}`
          break
        case ExtensionType.TWEET:
          extension.tweetToAdd.value = {
            url: echoExtension.payload.url,
            username: echoExtension.payload.username,
            statusId: echoExtension.payload.statusId,
          }
          extension.extensionToAdd.value.extension = echoExtension.payload.url
          break
      }
    }

    tagToAdd.value = (echo.tags ?? [])
      .map((tag) => tag.name)
      .filter((name): name is string => Boolean(name))
    echoToAdd.value.visibility = echo.visibility === 'private' ? 'private' : 'public'
    echoToAdd.value.layout = echo.layout || ImageLayout.WATERFALL
  }

  const startUpdate = async (echo: Echo) => {
    const target = await getEcho(echo.id).catch(() => echo)
    session.value = { kind: 'update', echo: target }
    clearEditor()
    seedUpdateDraft(target)
    theToast.info(t('editor.enteredUpdateMode'))
  }

  const handleExitUpdateMode = () => {
    clearEditor()
    session.value = { kind: 'compose' }
    setMode(Mode.ECH0)
    theToast.info(t('editor.exitUpdateModeSuccess'))
  }

  const init = () => {
    draft.initDraftLifecycle()
  }

  return {
    ShowEditor,

    currentMode,

    isSubmitting,
    session,
    isUpdateMode,
    updateEcho,
    fileUploading: files.fileUploading,

    echoToAdd,
    isPrivate,

    hasContent,
    hasFile: files.hasFile,
    hasExtension: extension.hasExtension,

    filesToAdd: files.filesToAdd,
    selectedCategory: files.selectedCategory,
    mediaCategory: files.mediaCategory,
    effectiveCategory: files.effectiveCategory,

    websiteToAdd: extension.websiteToAdd,
    videoURL: extension.videoURL,
    musicURL: extension.musicURL,
    githubRepo: extension.githubRepo,
    extensionToAdd: extension.extensionToAdd,
    locationToAdd: extension.locationToAdd,
    tweetToAdd: extension.tweetToAdd,
    extensionPreview: extension.extensionPreview,
    tagToAdd,

    init,
    setMode,
    toggleMode,
    clearEditor,
    setSelectedCategory: files.setSelectedCategory,
    handleAddOrUpdateEcho,
    handleAddOrUpdate,
    handleExitUpdateMode,
    startUpdate,
    checkEchoExtension: extension.checkEchoExtension,
    clearExtension: extension.clearExtension,
    removeExtension: extension.removeExtension,
    handleUppyUploaded,
    setFilesToAdd: files.setFilesToAdd,
    reorderFilesByIds: files.reorderFilesByIds,
    removeFileAt: files.removeFileAt,
  }
})
