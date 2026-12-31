<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from './i18n'
import { useTheme, type Theme } from './theme'

const { locale, locales, setLocale, t } = useI18n()
const { choice, setTheme } = useTheme()
const id = useId()
function pick(event: Event) {
  const list = event.target as HTMLSelectElement
  // Until the pack arrives the list shows the language that is on screen.
  void setLocale(list.value).then(() => { list.value = locale.value })
}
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
    <div v-if="locales.length <= 3" class="ds-switch" role="group" :aria-labelledby="`${id}-language`">
      <button v-for="{ tag, name } in locales" :key="tag" class="ds-option" type="button" :lang="tag" :aria-pressed="locale === tag" @click="setLocale(tag)">{{ name }}</button>
    </div>
    <select v-else :aria-labelledby="`${id}-language`" :value="locale" @change="pick">
      <option v-for="{ tag, name } in locales" :key="tag" :value="tag" :lang="tag">{{ name }}</option>
    </select>
  </div>
</template>
