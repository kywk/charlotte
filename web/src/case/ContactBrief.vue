<script setup lang="ts">
import { shallowRef } from 'vue'
import { ElButton } from 'element-plus'

const props = defineProps<{ path: string[]; text: string; suggestion?: string }>()
const feedback = shallowRef('')
async function copy() {
  try {
    await navigator.clipboard.writeText(props.text)
    feedback.value = '已複製，請核對後再轉述。'
  } catch {
    feedback.value = '無法使用剪貼簿，請選取下方說明手動複製。'
  }
}
</script>

<template>
  <div class="brief">
    <h3>呼叫經過</h3>
    <ol aria-label="呼叫順序">
      <li v-for="(name, i) in path" :key="i">
        <span v-if="i" aria-hidden="true">→</span>
        <b>{{ name }}<small>{{ !i ? '回報失敗' : i === path.length - 1 ? '回傳錯誤' : '轉傳錯誤' }}</small></b>
      </li>
    </ol>
    <div class="bar">
      <h3>聯絡說明</h3>
      <ElButton @click="copy">複製聯絡說明</ElButton>
    </div>
    <p v-if="feedback" role="status">{{ feedback }}</p>
    <p class="message">{{ text }}</p>
    <small v-if="suggestion">含 AI 建議，請核對後使用。收件人依責任目錄與班表決定。</small>
  </div>
</template>

<style scoped>
h3 { margin:0; font-size:16px; }
ol,li,.bar { display:flex; align-items:center; gap:10px; }
ol,.bar { flex-wrap:wrap; }
ol { padding:0; margin:10px 0 18px; list-style:none; }
li,b { min-width:0; }
b { background:var(--tint); color:var(--accent); padding:8px 14px; border-radius:7px; }
li:last-child b { color:var(--danger); background:color-mix(in srgb,var(--danger) 7%,var(--panel)); }
small { display:block; font-weight:400; color:var(--muted); }
b small { color:inherit; }
.bar { justify-content:space-between; }
.message { user-select:all; line-height:1.7; margin:8px 0; }
</style>
