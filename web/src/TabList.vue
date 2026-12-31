<script setup lang="ts">
import { nextTick, useTemplateRef, watch } from 'vue'
import { panelId, tabId, type Tab } from './tabs'

const selected = defineModel<string>({ required: true })
// `panel` names one panel that all tabs share, for a list that is read anew for each tab.
const { id, tabs, panel } = defineProps<{ id: string; label: string; tabs: Tab[]; panel?: string }>()
const list = useTemplateRef('list')

function move(event: KeyboardEvent) {
  if (event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return
  const at = tabs.findIndex(tab => tab.key === selected.value)
  const last = tabs.length - 1
  const next = { ArrowRight: at === last ? 0 : at + 1, ArrowLeft: at <= 0 ? last : at - 1, Home: 0, End: last }[event.key]
  if (next === undefined) return
  event.preventDefault()
  selected.value = tabs[next]!.key
  void nextTick(() => document.getElementById(tabId(id, selected.value))?.focus())
}

// A tab opened from elsewhere on the page may be outside a narrow strip.
watch(selected, key => {
  const tab = document.getElementById(tabId(id, key))
  if (!tab || !list.value) return
  const { left, right } = list.value.getBoundingClientRect(), box = tab.getBoundingClientRect()
  if (box.left < left) list.value.scrollLeft -= left - box.left
  else if (box.right > right) list.value.scrollLeft += box.right - right
}, { flush: 'post' })
</script>

<template>
  <div ref="list" class="ds-tabs" role="tablist" :aria-label="label" @keydown="move">
    <button v-for="tab in tabs" :id="tabId(id, tab.key)" :key="tab.key" type="button" class="ds-tab" role="tab"
      :aria-selected="selected === tab.key" :aria-controls="panel ?? panelId(id, tab.key)" :tabindex="selected === tab.key ? 0 : -1"
      @click="selected = tab.key">{{ tab.label }}<span v-if="tab.count !== undefined" class="ds-tab-count">{{ tab.count }}</span></button>
  </div>
</template>
