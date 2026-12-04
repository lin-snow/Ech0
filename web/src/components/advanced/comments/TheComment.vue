<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <section id="comments" class="w-full sm:max-w-lg mx-auto mt-4">
    <div class="flex items-center justify-between gap-2 mb-2">
      <div class="flex items-center gap-1.5 text-[var(--color-text-primary)]">
        <Comments class="h-4 w-4" aria-hidden="true" />
        <span class="text-sm font-semibold">
          {{ t('commentSection.commentCount', { count: comments.length }) }}
        </span>
      </div>
      <button
        v-if="formMeta?.enabled"
        type="button"
        class="text-xs font-semibold text-[var(--color-text-secondary)] hover:text-[var(--color-text-primary)]"
        @click="formExpanded = !formExpanded"
      >
        {{ t('commentSection.publishComment') }}
      </button>
    </div>

    <div
      v-if="formMeta && !formMeta.enabled"
      class="rounded-lg border border-[var(--color-border-subtle)] p-3 text-sm text-[var(--color-text-muted)]"
    >
      {{ t('commentSection.disabled') }}
    </div>

    <form
      v-else-if="formExpanded"
      class="rounded-lg border border-[var(--color-border-subtle)] p-3 mb-3"
      @submit.prevent="submitComment"
    >
      <div v-if="replyTarget" class="flex items-center justify-between gap-2 mb-2 text-xs">
        <span class="truncate text-[var(--color-text-muted)]">
          {{ t('commentSection.replyingTo', { nickname: replyTarget.authorName }) }}
        </span>
        <button type="button" class="font-semibold" @click="cancelReply">
          {{ t('commentSection.cancelReply') }}
        </button>
      </div>

      <div v-if="!userStore.isLogin" class="grid grid-cols-2 gap-2 mb-2">
        <input
          v-model.trim="form.authorName"
          type="text"
          class="comment-input"
          :placeholder="t('commentSection.nicknameRequired')"
        />
        <input
          v-model.trim="form.authorEmail"
          type="email"
          class="comment-input"
          :placeholder="t('commentSection.emailRequired')"
        />
        <input
          v-model.trim="form.authorWebsite"
          type="url"
          class="comment-input col-span-2"
          :placeholder="t('commentSection.websiteOptional')"
        />
      </div>

      <textarea
        v-model.trim="form.content"
        class="comment-input min-h-24 resize-y"
        :placeholder="t('commentSection.commentPlaceholder')"
        maxlength="200"
      />

      <div v-if="form.content" class="mt-2 rounded-md bg-[var(--color-bg-muted)] p-2">
        <div class="text-[0.68rem] font-semibold text-[var(--color-text-muted)] mb-1">
          {{ t('commentSection.livePreview') }}
        </div>
        <TheMdPreview :content="form.content" />
      </div>

      <input v-model="form.honeypot" type="text" tabindex="-1" autocomplete="off" class="hidden" />

      <CapWidget v-if="formMeta?.captchaEnabled" ref="captchaWidget" :lang="locale" class="mt-2" />

      <div class="flex items-center justify-between gap-2 mt-2">
        <span class="text-xs text-[var(--color-text-muted)]">{{ form.content.length }}/200</span>
        <BaseButton type="submit" :disabled="submitting || !canSubmit">
          {{ submitting ? t('commentSection.submitting') : t('commentSection.submitComment') }}
        </BaseButton>
      </div>

      <p v-if="notice" class="mt-2 text-xs text-[var(--color-text-muted)]">
        {{ notice }}
      </p>
    </form>

    <TheLoadingIndicator v-if="loading" size="sm" :label="t('commentSection.loading')" />
    <p v-else-if="comments.length === 0" class="text-sm text-[var(--color-text-muted)]">
      {{ t('commentSection.empty') }}
    </p>
    <div v-else class="flex flex-col gap-2">
      <article
        v-for="item in topLevel"
        :id="anchorId(item.id)"
        :key="item.id"
        class="comment-card"
        :class="{ 'comment-flash': highlightedId === item.id }"
      >
        <span v-if="item.hot" class="comment-hot">Hot</span>
        <CommentRow :comment="item" :floor="floorOf(item.id)" @reply="startReply" />
        <div v-if="repliesOf(item.id).length" class="comment-replies">
          <div v-for="reply in repliesOf(item.id)" :key="reply.id" :id="anchorId(reply.id)">
            <CommentRow
              :comment="reply"
              :floor="floorOf(reply.id)"
              :parent="commentMap.get(reply.parentId)"
              :parent-floor="reply.parentId ? floorOf(reply.parentId) : 0"
              @reply="startReply"
              @jump="jumpTo"
            />
          </div>
        </div>
      </article>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ApiError,
  createComment,
  getCommentForm,
  listEchoComments,
  type Comment,
  type CommentForm,
} from '@/api'
import { useUserStore } from '@/stores'
import { theToast } from '@/utils/toast'
import CapWidget from '@/components/common/CapWidget.vue'
import BaseButton from '@/components/common/BaseButton.vue'
import TheLoadingIndicator from '@/components/common/TheLoadingIndicator.vue'
import { TheMdPreview } from '@/components/advanced/md'
import Comments from '@/components/icons/comments.vue'
import CommentRow from './CommentRow.vue'

const props = defineProps<{ echoId: string }>()

const { t, locale } = useI18n()
const userStore = useUserStore()

const comments = ref<Comment[]>([])
const formMeta = ref<CommentForm | null>(null)
const loading = ref(false)
const submitting = ref(false)
const formExpanded = ref(false)
const notice = ref('')
const replyTarget = ref<Comment | null>(null)
const captchaWidget = ref<InstanceType<typeof CapWidget> | null>(null)
const highlightedId = ref<string | null>(null)

const form = reactive({
  authorName: '',
  authorEmail: '',
  authorWebsite: '',
  content: '',
  honeypot: '',
})

const PROFILE_KEY = 'ech0:comment-guest-profile'

const commentMap = computed(() => new Map(comments.value.map((c) => [c.id, c])))

const rootIdOf = (item: Comment) => {
  let cur = item
  const seen = new Set<string>()
  while (cur.parentId && commentMap.value.has(cur.parentId) && !seen.has(cur.id)) {
    seen.add(cur.id)
    cur = commentMap.value.get(cur.parentId)!
  }
  return cur.id
}

const topLevel = computed(() =>
  comments.value.filter((c) => !c.parentId || !commentMap.value.has(c.parentId)),
)

const repliesOf = (rootId: string) =>
  comments.value.filter(
    (c) => c.parentId && commentMap.value.has(c.parentId) && rootIdOf(c) === rootId,
  )

const floors = computed(() => {
  const ordered = [...comments.value].sort((a, b) => {
    const delta = Date.parse(a.createdAt) - Date.parse(b.createdAt)
    if (delta !== 0) return delta
    return a.id < b.id ? -1 : 1
  })
  return new Map(ordered.map((c, i) => [c.id, i + 1]))
})

const floorOf = (id: string) => floors.value.get(id) ?? 0
const anchorId = (id: string) => `comment-${id}`

const canSubmit = computed(() => form.content.trim().length > 0 && (userStore.isLogin || guestReady.value))
const guestReady = computed(() => Boolean(form.authorName && form.authorEmail))

let formFetchedAt = 0

const loadGuestProfile = () => {
  try {
    const raw = localStorage.getItem(PROFILE_KEY)
    if (!raw) return
    const saved = JSON.parse(raw) as Partial<typeof form>
    form.authorName = saved.authorName || ''
    form.authorEmail = saved.authorEmail || ''
    form.authorWebsite = saved.authorWebsite || ''
  } catch {}
}

const saveGuestProfile = () => {
  if (userStore.isLogin) return
  try {
    localStorage.setItem(
      PROFILE_KEY,
      JSON.stringify({
        authorName: form.authorName,
        authorEmail: form.authorEmail,
        authorWebsite: form.authorWebsite,
      }),
    )
  } catch {}
}

const load = async () => {
  loading.value = true
  try {
    const [meta, thread] = await Promise.all([
      getCommentForm(props.echoId),
      listEchoComments(props.echoId),
    ])
    formMeta.value = meta
    formFetchedAt = Date.now()
    comments.value = thread.items
  } catch {
    theToast.error(String(t('common.requestFailed')))
  } finally {
    loading.value = false
  }
}

const ensureFormToken = async (): Promise<string> => {
  const meta = formMeta.value
  if (!meta) return ''
  const maxAge = Number(meta.maxAgeSeconds) * 1000
  if (maxAge > 0 && Date.now() - formFetchedAt > maxAge * 0.8) {
    const fresh = await getCommentForm(props.echoId)
    formMeta.value = fresh
    formFetchedAt = Date.now()
    return fresh.formToken
  }
  return meta.formToken
}

const waitForMinimumDelay = async () => {
  const min = Number(formMeta.value?.minSubmitMs ?? 0)
  const elapsed = Date.now() - formFetchedAt
  if (min > elapsed) await new Promise((resolve) => setTimeout(resolve, min - elapsed))
}

const startReply = (item: Comment) => {
  replyTarget.value = item
  formExpanded.value = true
  nextTick(() => document.getElementById('comments')?.scrollIntoView({ behavior: 'smooth' }))
}

const cancelReply = () => {
  replyTarget.value = null
}

const jumpTo = async (id: string) => {
  document.getElementById(anchorId(id))?.scrollIntoView({ behavior: 'smooth', block: 'center' })
  highlightedId.value = null
  await nextTick()
  highlightedId.value = id
  setTimeout(() => {
    highlightedId.value = null
  }, 1600)
}

const submitComment = async () => {
  if (!canSubmit.value || submitting.value) return
  const formToken = await ensureFormToken()
  if (!formToken) return
  let captchaToken = ''
  if (formMeta.value?.captchaEnabled) {
    try {
      captchaToken = await captchaWidget.value!.solve()
    } catch {
      theToast.error(String(t('commentSection.completeCaptchaFirst')))
      return
    }
  }
  submitting.value = true
  try {
    await waitForMinimumDelay()
    const content = form.content.trim()
    await createComment({
      echoId: props.echoId,
      parentId: replyTarget.value?.id ?? '',
      authorName: form.authorName,
      authorEmail: form.authorEmail,
      authorWebsite: form.authorWebsite,
      content,
      formToken,
      honeypot: form.honeypot,
      captchaToken,
    })
    saveGuestProfile()
    const approved =
      userStore.isLogin || !formMeta.value?.requireApproval
    notice.value = approved
      ? String(t('commentSection.commentPublished'))
      : String(t('commentSection.commentSubmittedPending'))
    theToast.success(notice.value)
    form.content = ''
    form.honeypot = ''
    replyTarget.value = null
    captchaWidget.value?.reset()
    formFetchedAt = Date.now()
    if (approved) await load()
  } catch (error) {
    theToast.error(error instanceof ApiError && error.message ? error.message : String(t('common.requestFailed')))
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  loadGuestProfile()
  void load()
})
</script>

<style scoped>
.comment-input {
  width: 100%;
  border: 1px solid var(--color-border-subtle);
  border-radius: 7px;
  background: var(--color-bg-muted);
  padding: 0.45rem 0.6rem;
  font-size: 0.8rem;
  color: var(--color-text-primary);
  outline: none;
}

.comment-input:focus {
  border-color: var(--color-text-muted);
}

.comment-card {
  position: relative;
  border: 1px solid var(--color-border-subtle);
  border-radius: 7px;
  padding: 0.6rem 0.7rem;
  background: var(--color-bg-muted);
}

.comment-hot {
  position: absolute;
  top: 0.45rem;
  right: 0.5rem;
  font-size: 0.62rem;
  font-weight: 700;
  color: #ef4444;
}

.comment-replies {
  margin-top: 0.55rem;
  margin-left: 0.35rem;
  padding-left: 0.7rem;
  border-left: 1px solid var(--color-border-subtle);
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
}

.comment-flash {
  animation: comment-flash 1.6s ease-out;
}

@keyframes comment-flash {
  0%,
  55% {
    box-shadow: 0 0 0 2px rgb(14 165 233 / 50%);
  }
  100% {
    box-shadow: 0 0 0 2px rgb(14 165 233 / 0%);
  }
}
</style>
