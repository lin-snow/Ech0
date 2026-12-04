<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <TheImageGallery
    v-if="imageFiles.length > 0"
    :images="imageFiles"
    :layout="layout"
    :priority="priority"
  />
  <TheAudioPlayer v-else-if="audioFiles.length > 0" :files="audioFiles" />
  <TheVideoPlayer v-else-if="videoFiles.length > 0" :files="videoFiles" />
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import type { Echo } from '@/api'
import { getEchoFilesBy } from '@/utils/echo'
import TheAudioPlayer from './audio/TheAudioPlayer.vue'
import TheVideoPlayer from './video/TheVideoPlayer.vue'

const TheImageGallery = defineAsyncComponent(() => import('./image/TheImageGallery.vue'))

const props = withDefaults(
  defineProps<{
    echo: Echo
    layout?: string
    priority?: boolean
  }>(),
  { priority: false },
)

const imageFiles = computed(() =>
  getEchoFilesBy(props.echo, { categories: ['image'], dedupeBy: 'id' }),
)
const audioFiles = computed(() =>
  getEchoFilesBy(props.echo, { categories: ['audio'], dedupeBy: 'id' }),
)
const videoFiles = computed(() =>
  getEchoFilesBy(props.echo, { categories: ['video'], dedupeBy: 'id' }),
)
</script>

<style scoped></style>
