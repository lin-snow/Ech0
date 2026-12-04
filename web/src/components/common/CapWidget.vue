<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div class="flex justify-center mb-4">
    <cap-widget ref="widget" :data-cap-api-endpoint="endpoint" :data-cap-lang="lang" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import type { CapWidget as CapWidgetElement } from '@cap.js/widget'

// Fixed on both sides: the server registers this single site key.
const endpoint = '/cap/ech0'

defineProps<{ lang?: string }>()

const widget = ref<CapWidgetElement | null>(null)

// The widget ships its own CSS and registers the custom element on import;
// keeping it out of the main bundle matters for anonymous first paint.
let loading: Promise<void> | null = null
function load() {
  loading ??= import('@cap.js/widget').then(() => undefined)
  return loading
}

/** Solves a fresh challenge and returns its single-use redeem token. */
async function solve(): Promise<string> {
  await load()
  const el = widget.value
  if (!el || typeof el.solve !== 'function') throw new Error('captcha widget is unavailable')
  const result = await el.solve()
  if (!result.success || !result.token) throw new Error('captcha was not solved')
  return result.token
}

function reset() {
  widget.value?.reset()
}

onMounted(() => {
  void load()
})

defineExpose({ solve, reset })
</script>
