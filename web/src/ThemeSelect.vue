<script setup lang="ts">
import { themes, usePreferences, type Theme } from './preferences'

defineProps<{ label: string }>()
const prefs = usePreferences()
</script>

<template>
  <label class="theme">{{ label }}
    <select :value="prefs.theme" @change="prefs.setTheme(($event.target as HTMLSelectElement).value as Theme)">
      <option v-for="(label, key) in themes" :key="key" :value="key">{{ label }}</option>
    </select>
  </label>
</template>
