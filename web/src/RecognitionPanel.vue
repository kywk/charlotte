<script setup lang="ts">
import { computed, onScopeDispose, reactive, shallowRef, useId } from 'vue'
import { ElButton } from 'element-plus'
import { json, refusal } from './api'
import { fileName, methods, outcome, poll, problem, type Attachment, type Provider, type Ticket } from './attachments'
import { time } from './ops'
import { clueLabels, write, type Clues } from './desk'
import { mergeLabels, t, useMessage } from './i18n'
import { useSession } from './session'

type Key = keyof Clues
const { attachment, current } = defineProps<{ attachment: Attachment; current: Clues }>()
const emit = defineEmits<{ adopt: [key: Key, value: string] }>()

const session = useSession()
const labels: Record<Key, string> = mergeLabels(clueLabels, { get message() { return t('clue.message') } })
const id = useId()
const method = shallowRef<keyof typeof methods>('ocr')
const consent = shallowRef(false)
const providers = shallowRef<Provider[]>([])
const provider = shallowRef('')
const choices = computed(() => providers.value.filter(item => item.method === method.value))
const ticket = shallowRef<Ticket>()
const earlier = shallowRef<Ticket[]>([])
const waiting = shallowRef(false)
const error = useMessage()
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
    error.value = () => problem(cause)
    if (refusal(cause) === 'denied') await session.verify()
  } finally {
    if (!signal.aborted) waiting.value = false
  }
}

function show(next?: Ticket) {
  for (const key of Object.keys(found) as Key[]) delete found[key]
  ticket.value = next
  Object.assign(found, next?.clues)
}

const label = (item: Ticket) => time(item.createdAt!) + '　' + (plain.value ? t('recognition.local') : methods[item.method!]) +
  (item.state === 'completed' ? '' : t('recognition.unfinished'))
async function list(signal: AbortSignal) {
  const page = await json<{ items: Ticket[]; providers: Provider[] }>('/attachments/' + encodeURIComponent(attachment.id) + '/recognitions', { signal })
  if (signal.aborted) return
  earlier.value = page.items
  providers.value = page.providers
}

// Results outlive the page, so nobody has to send the file again.
void track(async signal => {
  await list(signal)
  if (signal.aborted) return
  show(earlier.value[0])
  if (unfinished.value) await follow(signal)
})

function choose(event: Event) {
  const next = earlier.value.find(item => item.id === (event.target as HTMLSelectElement).value)
  show(next)
  if (unfinished.value) void track(follow)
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
    const input = {
      method: method.value, allowExternal: !plain.value && consent.value,
      ...choices.value.length > 1 && provider.value ? { providerId: provider.value } : {},
    }
    const body = JSON.stringify(input)
    // Keep the key while the answer is unknown, so a retry cannot send the file twice.
    if (attempt.body !== body) attempt = { body, key: crypto.randomUUID() }
    const next = await write<Ticket>('/attachments/' + encodeURIComponent(attachment.id) + '/recognitions', input, signal, { key: attempt.key })
    if (signal.aborted) return
    attempt = { body: '', key: '' }
    show(next)
    consent.value = false
    await follow(signal)
    await list(signal)
  })
}

function stop() {
  controller.abort()
  waiting.value = false
}
</script>

<template>
  <div class="panel" role="group" :aria-label="t('recognition.named', { name: fileName(attachment) })">
    <div v-if="!unfinished" class="line">
      <template v-if="!plain">
        <label>{{ t('recognition.method') }}
          <select v-model="method" :disabled="waiting" @change="consent = false; provider = ''">
            <option v-for="(name, key) in methods" :key="key" :value="key">{{ name }}</option>
          </select>
        </label>
        <label v-if="choices.length > 1">{{ t('recognition.provider') }}
          <select v-model="provider" :disabled="waiting" @change="consent = false">
            <option value="">{{ t('common.choose') }}</option>
            <option v-for="item in choices" :key="item.id" :value="item.id">{{ item.id }}{{ item.external ? t('recognition.external') : '' }}</option>
          </select>
        </label>
        <label class="consent"><input v-model="consent" type="checkbox" :disabled="waiting"> {{ t('recognition.consent') }}</label>
      </template>
      <ElButton :loading="waiting" @click="start">{{ plain ? t('recognition.readClues') : ticket ? t('recognition.again') : t('recognition.start') }}</ElButton>
      <span class="hint">{{ plain ? t('recognition.localNote') : t('recognition.internalNote') }}</span>
    </div>
    <label v-if="earlier.length > 1 && !unfinished" class="earlier">{{ t('recognition.history') }}
      <select :value="ticket?.id" :disabled="waiting" @change="choose">
        <option v-for="item in earlier" :key="item.id" :value="item.id">{{ label(item) }}</option>
      </select>
    </label>
    <p v-if="error" role="alert">{{ error }}</p>
    <div role="status">
      <p v-if="unfinished && waiting">{{ t('recognition.running') }}</p>
      <p v-else-if="unfinished">{{ t('recognition.stopped') }}</p>
      <p v-else-if="ticket?.state === 'completed' && !keys.length">{{ t('recognition.nothing') }}</p>
      <p v-else-if="ticket?.state === 'completed'">{{ t('recognition.done') }}</p>
      <p v-else-if="ticket">{{ outcome(ticket) }}</p>
    </div>
    <ElButton v-if="unfinished && waiting" @click="stop">{{ t('recognition.stop') }}</ElButton>
    <ElButton v-else-if="unfinished" @click="track(follow)">{{ t('recognition.resume') }}</ElButton>
    <template v-if="ticket?.state === 'completed'">
      <div v-for="key in keys" :key="key" class="clue">
        <label :for="id + key">{{ t('recognition.field', { name: labels[key] }) }}</label>
        <!-- An empty form attribute keeps Enter from submitting the case. -->
        <textarea v-if="key === 'message'" :id="id + key" v-model="found[key]" form="" rows="3" maxlength="8192" />
        <input v-else :id="id + key" v-model.trim="found[key]" form="">
        <ElButton :disabled="!found[key] || found[key] === current[key]" :aria-label="(current[key] ? t('recognition.replace') : t('recognition.use')) + labels[key]"
          @click="emit('adopt', key, found[key]!)">
          {{ found[key] && found[key] === current[key] ? t('recognition.used') : current[key] ? t('recognition.replace') : t('recognition.use') }}
        </ElButton>
        <span v-if="current[key] && current[key] !== found[key]" class="hint">{{ t('recognition.current', { value: current[key] }) }}</span>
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
.earlier { margin: 8px 0; }
.hint { color: var(--muted); padding-block: 8px; overflow-wrap: anywhere; }
.clue { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 0 8px; align-items: center; margin-top: 10px; }
.clue label, .clue .hint { grid-column: 1 / -1; margin: 0; padding: 0; }
</style>
