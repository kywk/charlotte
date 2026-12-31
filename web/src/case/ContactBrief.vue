<script setup lang="ts">
import { t, useMessage } from '../i18n'
import { ElButton } from 'element-plus'

const props = defineProps<{ path: string[]; text: string; suggestion?: string }>()
const feedback = useMessage()
async function copy() {
  try {
    await navigator.clipboard.writeText(props.text)
    feedback.value = () => t('contact.copied')
  } catch {
    feedback.value = () => t('contact.copyFailed')
  }
}
</script>

<template>
  <div class="brief">
    <h3>{{ t('contact.path') }}</h3>
    <ol :aria-label="t('contact.order')">
      <li v-for="(name, i) in path" :key="i">
        <span v-if="i" aria-hidden="true">→</span>
        <b>{{ name }}<small>{{ !i ? t('contact.reported') : i === path.length - 1 ? t('contact.returned') : t('contact.relayed') }}</small></b>
      </li>
    </ol>
    <div class="bar">
      <h3>{{ t('contact.title') }}</h3>
      <ElButton @click="copy">{{ t('contact.copy') }}</ElButton>
    </div>
    <p v-if="feedback" role="status">{{ feedback }}</p>
    <p class="message">{{ text }}</p>
    <small v-if="suggestion">{{ t('contact.note') }}</small>
  </div>
</template>

<style scoped>
h3 { margin:0; font-size:15px; }
ol,li,.bar { display:flex; align-items:center; gap:10px; }
ol,.bar { flex-wrap:wrap; }
ol { padding:0; margin:10px 0 18px; list-style:none; }
li,b { min-width:0; }
b { background:var(--tint); color:var(--accent); padding:8px 14px; border-radius:8px; }
li:last-child b { color:var(--danger); background:color-mix(in srgb,var(--danger) 7%,var(--panel)); }
small { display:block; font-weight:400; color:var(--muted); }
b small { color:inherit; }
.bar { justify-content:space-between; }
.message { user-select:all; line-height:1.7; margin:8px 0; }
</style>
