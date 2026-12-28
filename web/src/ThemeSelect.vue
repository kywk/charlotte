<script setup lang="ts">
import { useI18n } from './i18n'
import { usePreferences, type Theme } from './preferences'

defineProps<{ label: string }>()
const prefs = usePreferences()
const { t } = useI18n()
const keys: Theme[] = ['system', 'light', 'dark']
</script>

<template>
  <label class="theme">{{ label }}
    <select :value="prefs.theme" @change="prefs.setTheme(($event.target as HTMLSelectElement).value as Theme)">
      <option v-for="key in keys" :key="key" :value="key">{{ t(`app.theme.${key}`) }}</option>
    </select>
  </label>
</template>
