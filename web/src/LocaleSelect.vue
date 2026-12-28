<script setup lang="ts">
import { useI18n, type Locale } from './i18n'

defineProps<{ label?: string }>()
const { locale, locales, setLocale, t } = useI18n()
</script>

<template>
  <label class="theme">{{ label ?? t('app.language') }}
    <select :value="locale" @change="setLocale(($event.target as HTMLSelectElement).value as Locale)">
      <option v-for="(name, code) in locales" :key="code" :value="code">{{ name }}</option>
    </select>
  </label>
</template>
