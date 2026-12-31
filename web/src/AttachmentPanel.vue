<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import { ElButton } from 'element-plus'
import { accepted, attachmentStates, fileName, mediaTypes, size, type Attachment } from './attachments'
import { t } from './i18n'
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
    <label>{{ t('files.choose') }}
      <input type="file" multiple :accept="accepted" :disabled="disabled" @change="choose">
    </label>
    <span class="hint">{{ t('files.limits') }}</span>
  </div>
  <p v-if="error" role="alert">{{ error }}</p>
  <ul v-if="items.length || uploads.length" class="files" :aria-label="t('files.list')">
    <li v-for="item in items" :key="item.id">
      <div class="line">
        <b>{{ fileName(item) }}</b>
        <span class="hint">{{ mediaTypes[item.mediaType] ?? item.mediaType }} · {{ size(item.bytes) }}</span>
        <span class="ds-status" :data-tone="item.state === 'available' ? 'success' : item.state === 'blocked' ? 'danger' : undefined" role="status">{{ attachmentStates[item.state] }}</span>
        <ElButton v-if="item.state === 'available'" size="small" :aria-label="t('files.downloadNamed', { name: fileName(item) })" @click="files.download(item)">{{ t('files.download') }}</ElButton>
        <ElButton v-if="writable && item.removable" size="small" :disabled="disabled" :aria-label="t('files.deleteNamed', { name: fileName(item) })" @click="files.remove(item)">{{ t('common.delete') }}</ElButton>
      </div>
      <p v-if="item.state === 'blocked'" class="hint">{{ t('files.blockedNote') }}</p>
      <slot name="item" :item="item" />
    </li>
    <li v-for="item in uploads" :key="item.key">
      <div class="line">
        <b>{{ item.file.name }}</b>
        <span v-if="!item.error" role="status">{{ t('files.uploading') }}</span>
        <template v-else>
          <span role="alert">{{ t('files.notUploaded', { error: item.error() }) }}</span>
          <ElButton v-if="item.retry" size="small" :aria-label="t('files.retryNamed', { name: item.file.name })" @click="files.retry(item.key)">{{ t('app.retry') }}</ElButton>
          <ElButton size="small" :aria-label="t('files.removeNamed', { name: item.file.name })" @click="files.dismiss(item.key)">{{ t('files.remove') }}</ElButton>
        </template>
      </div>
    </li>
  </ul>
  <p v-else class="hint">{{ t('files.none') }}</p>
</template>

<style scoped>
.drop { padding: 12px 16px; border: 1px dashed var(--line); border-radius: 8px; }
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
</style>
