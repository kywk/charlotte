<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import { ElButton } from 'element-plus'
import { accepted, attachmentStates, mediaTypes, size, type Attachment } from './attachments'
import type { useAttachments } from './useAttachments'

const { files, writable = false, disabled = false } = defineProps<{
  files: ReturnType<typeof useAttachments>
  writable?: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{ add: [files: File[]] }>()
defineSlots<{ item(props: { item: Attachment }): unknown }>()
const { items, uploads, error } = files
const over = shallowRef(false)

function choose(event: Event) {
  const input = event.target as HTMLInputElement
  const chosen = [...input.files ?? []]
  // Choosing the same file again must still fire a change event.
  input.value = ''
  if (chosen.length) emit('add', chosen)
}

function drop(event: DragEvent) {
  over.value = false
  const dropped = [...event.dataTransfer?.files ?? []]
  if (dropped.length && !disabled) emit('add', dropped)
}

// A file dropped beside the target would replace the page and lose the input.
function keepPage(event: DragEvent) {
  if (event.dataTransfer?.types.includes('Files')) event.preventDefault()
}
onMounted(() => {
  window.addEventListener('dragover', keepPage)
  window.addEventListener('drop', keepPage)
})
onUnmounted(() => {
  window.removeEventListener('dragover', keepPage)
  window.removeEventListener('drop', keepPage)
})
</script>

<template>
  <div v-if="writable" class="drop" :class="{ over }" @dragover.prevent="over = !disabled" @dragleave="over = false" @drop.prevent="drop">
    <label>選擇檔案，或拖放到這裡
      <input type="file" multiple :accept="accepted" :disabled="disabled" @change="choose">
    </label>
    <span class="hint">PNG、JPEG、PDF 或文字檔，每個 10 MB 以內，最多 20 個。</span>
  </div>
  <p v-if="error" role="alert">{{ error }}</p>
  <ul v-if="items.length || uploads.length" class="files" aria-label="附件清單">
    <li v-for="item in items" :key="item.id">
      <div class="line">
        <b>{{ item.name }}</b>
        <span class="hint">{{ mediaTypes[item.mediaType] ?? item.mediaType }} · {{ size(item.bytes) }}</span>
        <span class="state" :class="item.state" role="status">{{ attachmentStates[item.state] }}</span>
        <ElButton v-if="item.state === 'available'" size="small" :aria-label="'下載 ' + item.name" @click="files.download(item)">下載</ElButton>
        <ElButton v-if="writable && item.removable" size="small" :disabled="disabled" :aria-label="'刪除 ' + item.name" @click="files.remove(item)">刪除</ElButton>
      </div>
      <p v-if="item.state === 'blocked'" class="hint">未通過掃描，無法下載或辨識。</p>
      <slot name="item" :item="item" />
    </li>
    <li v-for="item in uploads" :key="item.key">
      <div class="line">
        <b>{{ item.file.name }}</b>
        <span v-if="!item.error" role="status">上傳中…</span>
        <template v-else>
          <span role="alert">未上傳　{{ item.error }}</span>
          <ElButton v-if="item.retry" size="small" :aria-label="'重試 ' + item.file.name" @click="files.retry(item.key)">重試</ElButton>
          <ElButton size="small" :aria-label="'移除 ' + item.file.name" @click="files.dismiss(item.key)">移除</ElButton>
        </template>
      </div>
    </li>
  </ul>
  <p v-else class="hint">尚無附件。</p>
</template>

<style scoped>
.drop { padding: 12px 16px; border: 2px dashed var(--line); border-radius: 8px; }
.drop { display:flex; align-items:center; flex-wrap:wrap; gap:4px 18px; font-size:14px; }
.drop label { position:relative; margin:0; padding:8px 0; color:var(--accent); }
.drop input { position:absolute; inset:0; width:100%; height:100%; opacity:0; cursor:pointer; }
.drop label:focus-within { outline:2px solid var(--accent); outline-offset:3px; }
.drop + .hint { margin:4px 0; font-size:13px; }
.over { border-color: var(--accent); }
.hint { color: var(--muted); }
.files { list-style: none; margin: 12px 0 0; padding: 0; overflow-wrap: anywhere; }
.files li { padding-block: 12px; border-top: 1px solid var(--line); }
.files p { margin: 6px 0 0; }
.line { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; }
.state { padding: 0 8px; border: 1px solid; border-radius: 6px; color: var(--muted); }
.available { color: var(--accent); }
.blocked { color: var(--danger); }
</style>
