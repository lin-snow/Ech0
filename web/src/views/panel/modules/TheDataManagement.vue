<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
<!-- Copyright (C) 2025-2026 lin-snow -->
<template>
  <div class="w-full px-2">
    <TheGroupSetting
      group="setting.snapshot"
      :title="t('settingManagement.snapshotTitle')"
      :description="t('dataManagement.snapshotDescription')"
      :fields="snapshotFields"
      :defaults="SNAPSHOT_DEFAULTS"
    />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import TheGroupSetting, { type GroupField } from './TheSetting/TheGroupSetting.vue'

const { t } = useI18n()

const SNAPSHOT_DEFAULTS = { enabled: false, cron: '', retention: 0, target: '' }

const snapshotFields: GroupField[] = [
  { key: 'enabled', label: 'settingManagement.snapshotEnabled', type: 'switch' },
  { key: 'cron', label: 'settingManagement.snapshotCron' },
  { key: 'retention', label: 'settingManagement.snapshotRetention' },
  { key: 'target', label: 'settingManagement.snapshotTarget' },
]
</script>
