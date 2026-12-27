<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div
    ref="root"
    class="echo-livephoto-frame"
    :class="{ 'is-playing': playing, 'is-ready': videoReady, 'echo-livephoto--viewer': viewer }"
    @click.stop="handleLayerClick"
  >
    <video
      ref="video"
      class="echo-livephoto-video"
      :src="videoSrc"
      preload="none"
      muted
      playsinline
      disablepictureinpicture
      disableremoteplayback
      aria-hidden="true"
      tabindex="-1"
      @error="handleError"
      @ended="stop"
      @loadstart="handleLoadStart"
      @loadeddata="handleVideoReady"
      @playing="handleVideoReady"
    ></video>
    <span
      v-if="!failed"
      role="button"
      tabindex="0"
      class="echo-livephoto-badge"
      data-live-photo-badge
      :aria-pressed="playing"
      aria-label="LIVE"
      @click.stop="toggleBadge"
      @keydown.enter.stop.prevent="toggleBadge"
      @keydown.space.stop.prevent="toggleBadge"
      @pointerdown.stop
      @pointerup.stop
      @pointercancel.stop
    >
      <svg
        class="echo-livephoto-badge-icon"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <circle cx="12" cy="12" r="10" />
        <line x1="14.31" y1="8" x2="20.05" y2="17.94" />
        <line x1="9.69" y1="8" x2="21.17" y2="8" />
        <line x1="7.38" y1="12" x2="13.12" y2="2.06" />
        <line x1="9.69" y1="16" x2="3.95" y2="6.06" />
        <line x1="14.31" y1="16" x2="2.83" y2="16" />
        <line x1="16.62" y1="12" x2="10.88" y2="21.94" />
      </svg>
      <span aria-hidden="true">LIVE</span>
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { claimMediaFocus, onMediaFocus, onStopAllLivePhotos } from '@/utils/mediaFocus'

type PlayMode = 'preview' | 'full' | null
type PressState = { id: number; x: number; y: number; timer: ReturnType<typeof setTimeout> }

const LONG_PRESS_MS = 300
const MOVE_TOLERANCE = 10

const props = withDefaults(
  defineProps<{
    videoSrc: string
    viewer?: boolean
    host?: HTMLElement | null
  }>(),
  { viewer: false, host: null },
)

const emit = defineEmits<{ (e: 'open'): void }>()

const root = ref<HTMLElement | null>(null)
const video = ref<HTMLVideoElement | null>(null)
const mode = ref<PlayMode>(null)
const videoReady = ref(false)
const failed = ref(false)
const playing = computed(() => mode.value !== null)

let hostEl: HTMLElement | null = null
let offMediaFocus: (() => void) | null = null
let offStopAll: (() => void) | null = null
let press: PressState | null = null
let held = false
let token = 0

function stop() {
  token += 1
  mode.value = null
  videoReady.value = false
  const el = video.value
  if (!el) return
  el.pause()
  el.muted = true
}

function cancelPress() {
  if (!press) return
  clearTimeout(press.timer)
  press = null
}

async function start(withSound: boolean) {
  const el = video.value
  if (!el || failed.value) return
  const current = ++token
  mode.value = withSound ? 'full' : 'preview'
  videoReady.value = el.readyState >= 2
  el.muted = !withSound
  try {
    el.currentTime = 0
  } catch {
    // Some browsers reject seeking before metadata is available.
  }
  try {
    await el.play()
    if (withSound && current === token) claimMediaFocus(el)
  } catch (error) {
    if (current !== token) return
    if (withSound && error instanceof DOMException && error.name === 'NotAllowedError') {
      el.muted = true
      try {
        await el.play()
        return
      } catch {
        if (current !== token) return
      }
    }
    stop()
  }
}

function toggleBadge() {
  if (mode.value === 'full') stop()
  else void start(true)
}

function handleError() {
  stop()
  failed.value = true
}

function handleLoadStart() {
  failed.value = false
  videoReady.value = false
}

function handleVideoReady() {
  if (mode.value !== null) videoReady.value = true
}

function handleLayerClick() {
  if (held) {
    held = false
    return
  }
  if (props.viewer) return
  emit('open')
}

function onHostEnter(event: PointerEvent) {
  if (event.pointerType !== 'mouse' || mode.value !== null) return
  if (!window.matchMedia('(hover: hover) and (pointer: fine)').matches) return
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
  void start(false)
}

function onHostLeave(event: PointerEvent) {
  if (event.pointerType === 'mouse' && mode.value === 'preview') stop()
}

function onHostPointerDown(event: PointerEvent) {
  if (event.pointerType === 'mouse' || !event.isPrimary) return
  const target = event.target
  if (target instanceof Element && target.closest('[data-live-photo-badge]')) return
  cancelPress()
  held = false
  const timer = setTimeout(() => {
    held = true
    void start(true)
  }, LONG_PRESS_MS)
  press = { id: event.pointerId, x: event.clientX, y: event.clientY, timer }
}

function onHostPointerMove(event: PointerEvent) {
  if (!press || held || event.pointerId !== press.id) return
  if (
    Math.abs(event.clientX - press.x) > MOVE_TOLERANCE ||
    Math.abs(event.clientY - press.y) > MOVE_TOLERANCE
  ) {
    cancelPress()
  }
}

function onHostPointerRelease(event: PointerEvent) {
  if (!press || event.pointerId !== press.id) return
  cancelPress()
  if (held && mode.value === 'full') stop()
}

function onHostContextMenu(event: MouseEvent) {
  if (press || held || mode.value === 'full') event.preventDefault()
}

function onHostDragStart(event: DragEvent) {
  event.preventDefault()
}

function onHostClickCapture(event: MouseEvent) {
  if (!held) return
  event.preventDefault()
  event.stopPropagation()
  held = false
}

onMounted(() => {
  offMediaFocus = onMediaFocus((owner) => {
    if (owner !== video.value) stop()
  })
  offStopAll = onStopAllLivePhotos(() => {
    cancelPress()
    held = false
    stop()
  })
  hostEl = props.host ?? root.value?.closest('button') ?? root.value?.parentElement ?? null
  if (!hostEl) return
  hostEl.addEventListener('pointerenter', onHostEnter)
  hostEl.addEventListener('pointerleave', onHostLeave)
  hostEl.addEventListener('pointerdown', onHostPointerDown)
  hostEl.addEventListener('pointermove', onHostPointerMove)
  hostEl.addEventListener('pointerup', onHostPointerRelease)
  hostEl.addEventListener('pointercancel', onHostPointerRelease)
  hostEl.addEventListener('contextmenu', onHostContextMenu)
  hostEl.addEventListener('dragstart', onHostDragStart)
  hostEl.addEventListener('click', onHostClickCapture, true)
})

onBeforeUnmount(() => {
  cancelPress()
  token += 1
  offMediaFocus?.()
  offStopAll?.()
  if (hostEl) {
    hostEl.removeEventListener('pointerenter', onHostEnter)
    hostEl.removeEventListener('pointerleave', onHostLeave)
    hostEl.removeEventListener('pointerdown', onHostPointerDown)
    hostEl.removeEventListener('pointermove', onHostPointerMove)
    hostEl.removeEventListener('pointerup', onHostPointerRelease)
    hostEl.removeEventListener('pointercancel', onHostPointerRelease)
    hostEl.removeEventListener('contextmenu', onHostContextMenu)
    hostEl.removeEventListener('dragstart', onHostDragStart)
    hostEl.removeEventListener('click', onHostClickCapture, true)
  }
  video.value?.pause()
})

watch(
  () => props.videoSrc,
  () => {
    failed.value = false
    stop()
  },
)
</script>

<style scoped>
.echo-livephoto-frame {
  position: absolute;
  inset: 0;
  z-index: 1;
  overflow: hidden;
  border-radius: inherit;
  pointer-events: auto;
  user-select: none;
  -webkit-touch-callout: none;
}

.echo-livephoto-video {
  position: absolute;
  inset: 0;
  z-index: 1;
  width: 100%;
  height: 100%;
  object-fit: cover;
  opacity: 0;
  pointer-events: none;
  backface-visibility: hidden;
  transition: opacity 160ms ease;
}

.echo-livephoto-frame.is-playing.is-ready .echo-livephoto-video {
  opacity: 1;
}

.echo-livephoto-badge {
  position: absolute;
  top: 0.5rem;
  left: 0.5rem;
  z-index: 2;
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  min-height: 1.75rem;
  padding: 0.125rem 0.5rem 0.125rem 0.375rem;
  border: 0;
  border-radius: 9999px;
  background: rgb(255 255 255 / 72%);
  color: rgb(30 30 30);
  font-size: 0.6875rem;
  font-weight: 600;
  letter-spacing: 0.06em;
  line-height: 1;
  cursor: pointer;
  pointer-events: auto;
  backdrop-filter: blur(0.5rem) saturate(1.4);
  transition: background-color 160ms ease;
}

.echo-livephoto--viewer .echo-livephoto-badge {
  top: 0.75rem;
  left: 0.75rem;
}

.echo-livephoto-badge:focus-visible {
  outline: none;
  box-shadow: 0 0 0 3px var(--color-focus-ring);
}

.echo-livephoto-badge-icon {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
}

@media (prefers-reduced-motion: no-preference) {
  .echo-livephoto-video {
    transition:
      opacity 160ms ease,
      scale 600ms cubic-bezier(0.22, 1, 0.36, 1);
  }

  .echo-livephoto-frame.is-playing .echo-livephoto-video {
    scale: 1.03;
  }

  .echo-livephoto-frame.is-playing .echo-livephoto-badge-icon {
    animation: echo-live-spin 3s linear infinite;
  }
}

@media (prefers-reduced-motion: reduce) {
  .echo-livephoto-video,
  .echo-livephoto-badge {
    transition: none;
  }
}

@keyframes echo-live-spin {
  to {
    rotate: 1turn;
  }
}
</style>
