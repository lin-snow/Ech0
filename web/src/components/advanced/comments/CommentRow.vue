<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div class="flex items-start gap-2">
    <BaseAvatar
      :seed="avatarSeed"
      :size="28"
      alt="avatar"
      class="h-7 w-7 shrink-0 rounded-full object-cover"
    />
    <div class="min-w-0 flex-1">
      <div class="flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[0.72rem] leading-tight">
        <span class="text-[var(--color-text-muted)] tabular-nums">#{{ floor }}</span>
        <button
          v-if="parent && parentFloor"
          type="button"
          class="font-semibold text-[var(--color-text-muted)] hover:text-[#0ea5e9]"
          @click="emit('jump', parent.id)"
        >
          {{ t('commentSection.inReplyToFloor', { floor: parentFloorValue }) }}
        </button>
        <component
          :is="authorHref ? 'a' : 'span'"
          :href="authorHref || undefined"
          target="_blank"
          rel="noopener noreferrer nofollow"
          class="max-w-36 truncate font-semibold text-[var(--color-text-primary)]"
          :class="{ 'hover:text-[#0ea5e9]': authorHref }"
        >
          {{ comment.authorName }}
        </component>
        <span v-if="comment.source === 'member'" class="text-[0.62rem] font-semibold text-[#0ea5e9]">
          {{ t('commentSection.verifiedUser') }}
        </span>
        <span class="text-[var(--color-text-muted)]">·</span>
        <time class="whitespace-nowrap text-[var(--color-text-muted)]">
          {{ formatDate(comment.createdAt) }}
        </time>
      </div>
      <TheMdPreview class="mt-1 text-sm" :content="comment.content" />
      <button
        type="button"
        class="mt-1 text-[0.72rem] font-semibold text-[var(--color-text-muted)] hover:text-[#0ea5e9]"
        @click="emit('reply', comment)"
      >
        {{ t('commentSection.reply') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Comment } from '@/api'
import BaseAvatar from '@/components/common/BaseAvatar.vue'
import { TheMdPreview } from '@/components/advanced/md'
import { formatDate, safeExternalUrl } from '@/utils/other'

const props = defineProps<{
  comment: Comment
  floor: number
  parent?: Comment
  parentFloor?: number
}>()

const emit = defineEmits<{
  reply: [comment: Comment]
  jump: [id: string]
}>()

const { t } = useI18n()
const authorHref = computed(() => safeExternalUrl(props.comment.authorWebsite))
const avatarSeed = computed(() => `${props.comment.id}-${props.comment.authorName}-${props.comment.source}`)
const parentFloorValue = computed(() => props.parentFloor ?? 0)
</script>
