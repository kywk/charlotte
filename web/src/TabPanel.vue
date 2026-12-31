<script setup lang="ts">
import { panelId, tabId } from './tabs'

const selected = defineModel<string>({ required: true })
defineProps<{ id: string; name: string }>()
</script>

<template>
  <!-- A closed panel can still be found with the browser's own search, which then opens it. -->
  <div :id="panelId(id, name)" role="tabpanel" :aria-labelledby="tabId(id, name)"
    :hidden="selected === name ? false : 'until-found'" @beforematch="selected = name">
    <slot />
  </div>
</template>
