<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from './i18n'
import { useTheme, type Theme } from './theme'

const { locale, locales, setLocale, t } = useI18n()
const { choice, setTheme } = useTheme()
const id = useId()
const themes: Theme[] = ['system', 'light', 'dark']
</script>

<template>
  <div class="ds-pref">
    <span :id="`${id}-theme`">{{ t('app.theme') }}</span>
    <div class="ds-switch" role="group" :aria-labelledby="`${id}-theme`">
      <button v-for="theme in themes" :key="theme" class="ds-option" type="button" :aria-pressed="choice === theme" @click="setTheme(theme)">{{ t(`app.theme.${theme}`) }}</button>
    </div>
  </div>
  <div class="ds-pref">
    <span :id="`${id}-language`">{{ t('app.language') }}</span>
    <div class="ds-switch" role="group" :aria-labelledby="`${id}-language`">
      <button v-for="(name, code) in locales" :key="code" class="ds-option" type="button" :aria-pressed="locale === code" @click="setLocale(code)">{{ name }}</button>
    </div>
  </div>
</template>
