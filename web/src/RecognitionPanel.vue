<script setup lang="ts">
import { computed, onScopeDispose, reactive, shallowRef, useId } from 'vue'
import { ElButton } from 'element-plus'
import { HttpError, json } from './api'
import { methods, outcome, poll, problem, type Attachment, type Ticket } from './attachments'
import { clueLabels, write, type Clues } from './desk'
import { useSession } from './session'

type Key = keyof Clues
const { attachment, current } = defineProps<{ attachment: Attachment; current: Clues }>()
const emit = defineEmits<{ adopt: [key: Key, value: string] }>()

const session = useSession()
const labels: Record<Key, string> = { ...clueLabels, message: '錯誤訊息' }
const id = useId()
const method = shallowRef<keyof typeof methods>('ocr')
const consent = shallowRef(false)
const ticket = shallowRef<Ticket>()
const waiting = shallowRef(false)
const error = shallowRef('')
const found = reactive<Clues>({})
const plain = computed(() => attachment.mediaType === 'text/plain')
const unfinished = computed(() => ['pending', 'running'].includes(ticket.value?.state ?? ''))
const keys = computed(() => (Object.keys(labels) as Key[]).filter(key => ticket.value?.clues?.[key]))
let controller = new AbortController()
let attempt = { body: '', key: '' }
onScopeDispose(() => controller.abort())

async function track(work: (signal: AbortSignal) => Promise<void>) {
  controller.abort()
  controller = new AbortController()
  const { signal } = controller
  waiting.value = true
  error.value = ''
  try {
    await work(signal)
  } catch (cause) {
    if (signal.aborted) return
    error.value = problem(cause)
    if (cause instanceof HttpError && [401, 403].includes(cause.status)) await session.verify()
  } finally {
    if (!signal.aborted) waiting.value = false
  }
}

function follow(signal: AbortSignal) {
  return poll(signal, async () => {
    const next = await json<Ticket>('/jobs/' + encodeURIComponent(ticket.value!.id), { signal })
    if (signal.aborted) return true
    ticket.value = next
    if (unfinished.value) return false
    Object.assign(found, next.clues)
    return true
  })
}

function start() {
  void track(async signal => {
    const input = { method: method.value, allowExternal: !plain.value && consent.value }
    const body = JSON.stringify(input)
    // Keep the key while the answer is unknown, so a retry cannot send the file twice.
    if (attempt.body !== body) attempt = { body, key: crypto.randomUUID() }
    const next = await write<Ticket>('/attachments/' + encodeURIComponent(attachment.id) + '/recognitions', input, signal, { key: attempt.key })
    if (signal.aborted) return
    attempt = { body: '', key: '' }
    for (const key of Object.keys(found) as Key[]) delete found[key]
    ticket.value = next
    consent.value = false
    await follow(signal)
  })
}

function stop() {
  controller.abort()
  waiting.value = false
}
</script>

<template>
  <div class="panel" role="group" :aria-label="'辨識 ' + attachment.name">
    <div v-if="!unfinished" class="line">
      <template v-if="!plain">
        <label>辨識方式
          <select v-model="method" :disabled="waiting" @change="consent = false">
            <option v-for="(name, key) in methods" :key="key" :value="key">{{ name }}</option>
          </select>
        </label>
        <label class="consent"><input v-model="consent" type="checkbox" :disabled="waiting"> 同意送往外部辨識服務</label>
      </template>
      <ElButton :loading="waiting" @click="start">{{ plain ? '讀取線索' : ticket ? '再次辨識' : '開始辨識' }}</ElButton>
      <span class="hint">{{ plain ? '在本機讀取，不會送往外部。' : '未勾選時只使用內部服務。' }}</span>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <div role="status">
      <p v-if="unfinished && waiting">辨識中，可先填寫其他欄位。</p>
      <p v-else-if="unfinished">已停止等候，辨識可能仍在進行。可直接人工輸入。</p>
      <p v-else-if="ticket?.state === 'completed' && !keys.length">沒有找到可用線索。請改用人工輸入。</p>
      <p v-else-if="ticket?.state === 'completed'">已辨識。請逐欄核對，按「帶入」才會填入表單。</p>
      <p v-else-if="ticket">{{ outcome(ticket) }}</p>
    </div>
    <ElButton v-if="unfinished && waiting" @click="stop">停止等候</ElButton>
    <ElButton v-else-if="unfinished" @click="track(follow)">繼續查看結果</ElButton>
    <template v-if="ticket?.state === 'completed'">
      <div v-for="key in keys" :key="key" class="clue">
        <label :for="id + key">{{ labels[key] }}（辨識）</label>
        <!-- An empty form attribute keeps Enter from submitting the case. -->
        <textarea v-if="key === 'message'" :id="id + key" v-model="found[key]" form="" rows="3" maxlength="8192" />
        <input v-else :id="id + key" v-model.trim="found[key]" form="">
        <ElButton :disabled="!found[key] || found[key] === current[key]" :aria-label="(current[key] ? '取代' : '帶入') + labels[key]"
          @click="emit('adopt', key, found[key]!)">
          {{ found[key] && found[key] === current[key] ? '已帶入' : current[key] ? '取代' : '帶入' }}
        </ElButton>
        <span v-if="current[key] && current[key] !== found[key]" class="hint">表單目前為　{{ current[key] }}</span>
      </div>
    </template>
  </div>
</template>

<style scoped>
.panel { margin-top: 8px; }
.panel p { margin: 6px 0; }
.line { display: flex; flex-wrap: wrap; align-items: end; gap: 8px 16px; }
.line label { margin: 0; }
.line .consent { padding-block: 8px; font-weight: 400; }
.hint { color: var(--muted); padding-block: 8px; overflow-wrap: anywhere; }
.clue { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 0 8px; align-items: center; margin-top: 10px; }
.clue label, .clue .hint { grid-column: 1 / -1; margin: 0; padding: 0; }
</style>
