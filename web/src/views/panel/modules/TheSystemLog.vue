<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div class="w-full px-2">
    <PanelCard>
      <h1 class="text-lg font-bold text-[var(--color-text-primary)]">
        {{ t('systemLog.title') }}
      </h1>
      <p class="mt-2 text-sm text-[var(--color-text-secondary)]">
        {{ t('systemLog.backendUnavailable') }}
      </p>
      <p class="mt-1 text-xs text-[var(--color-text-muted)]">
        {{ t('systemLog.backendUnavailableHint') }}
      </p>
    </PanelCard>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import PanelCard from '@/layout/PanelCard.vue'

const { t } = useI18n()
</script>
