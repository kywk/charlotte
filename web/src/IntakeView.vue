<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { ElButton } from 'element-plus'
import { HttpError, json } from './api'
import { moment, stamp } from './clock'
import { useDirectory } from './directory'
import { clueLabels, priorities, progress, statuses, useDesk, useOperation, write,
  type Clues, type Draft, type Intake, type Page, type Receipt } from './desk'
import { useResource } from './useResource'
import { useAttachments } from './useAttachments'
import AttachmentPanel from './AttachmentPanel.vue'
import RecognitionPanel from './RecognitionPanel.vue'
import { useUnsaved } from './useUnsaved'

const desk = useDesk()
const directory = useDirectory()
void directory.refresh()
const { data: drafts, error: draftError, run: reloadDrafts } = useResource(async signal => {
  const items: Draft[] = []
  let cursor: string = ''
  do {
    const query = cursor ? '?' + new URLSearchParams({ cursor }) : ''
    const page: Page<Draft> = await json('/drafts' + query, { signal })
    items.push(...page.items)
    cursor = page.nextCursor ?? ''
  } while (cursor)
  return items
})
const { busy, error, run } = useOperation({
  unknown_attachment: '有附件已封鎖或過期，無法隨案受理。清單已更新，請確認後再送出。',
})
const files = useAttachments('draftId')
const { items: attachments, uploading } = files
const excluded = ref(new Set<string>())
const usable = (state: string) => state === 'scanning' || state === 'available'
const attachmentIds = computed(() => attachments.value
  .filter(item => usable(item.state) && !excluded.value.has(item.id)).map(item => item.id))
const form = ref<Intake & { clues: Clues }>({ clues: {} })
const current = shallowRef<Draft>()
const receipt = shallowRef<Receipt>()
const notice = shallowRef('')
const primaryClues = ['tracePrefix', 'occurredAt', 'errorCode', 'traceId'] as const
const otherClues = ['screen', 'reference', 'service', 'originalTime', 'timeZone'] as const
const suggestions = shallowRef<Clues>({})
function serialize(input: Intake) {
  return JSON.stringify(input, (_, value) => value === '' ? undefined : value)
}
const baseline = shallowRef(serialize(form.value))
const pending = new Map<string, { body: string; key: string }>()

function load(draft?: Draft) {
  current.value = draft
  form.value = { ...draft?.input, clues: { ...draft?.input.clues } }
  baseline.value = serialize(form.value)
  suggestions.value = {}
  excluded.value.clear()
  files.reset(draft?.attachments)
  receipt.value = undefined
  error.value = notice.value = ''
  pending.clear()
}

const dirty = computed(() => !receipt.value && serialize(form.value) !== baseline.value)
useUnsaved(() => dirty.value || uploading.value)
// Opening another page keeps the text in memory until this person comes back or signs out.
onBeforeRouteLeave(() => {
  desk.intake = dirty.value ? { form: form.value, draftId: current.value?.id } : undefined
})

function restore() {
  const kept = desk.intake
  if (!kept) return
  desk.intake = undefined
  form.value = kept.form
  notice.value = '已還原上次未送出的內容。'
  if (kept.draftId) void run(async signal => {
    let draft: Draft
    try {
      draft = await json<Draft>('/drafts/' + encodeURIComponent(kept.draftId!), { signal })
    } catch (cause) {
      // Sent or discarded elsewhere. The text can still become a new case.
      if (cause instanceof HttpError && cause.status === 404) return
      throw cause
    }
    current.value = draft
    baseline.value = serialize({ ...draft.input, clues: { ...draft.input.clues } })
    files.reset(draft.attachments)
  })
}

function clear() {
  if (window.confirm('清空目前輸入？已儲存的草稿不受影響。')) load()
}

function resume(id: string) {
  if (dirty.value && !window.confirm('以已儲存的草稿取代目前輸入？')) return
  void run(async signal => load(await json<Draft>('/drafts/' + encodeURIComponent(id), { signal })))
}

function discard(draft: Draft) {
  if (!window.confirm('確定捨棄這份草稿？')) return
  void run(async signal => {
    const response = await fetch('/api/v1/drafts/' + encodeURIComponent(draft.id), {
      method: 'DELETE', signal: AbortSignal.any([signal, AbortSignal.timeout(15000)]),
      headers: { 'X-Charlotte-CSRF': '1', 'Idempotency-Key': crypto.randomUUID(), 'If-Match': '"' + draft.version + '"' },
    })
    if (!response.ok) throw new HttpError(response.status)
    if (current.value?.id === draft.id) load()
    await reloadDrafts()
  })
}

function parse() {
  notice.value = ''
  suggestions.value = {}
  void run(async signal => {
    const result = await write<Clues>('/intake/parse', { text: form.value.clues.message }, signal)
    for (const key of Object.keys(clueLabels) as (keyof typeof clueLabels)[]) {
      if (!form.value.clues[key] && result[key]) form.value.clues[key] = result[key]
    }
    suggestions.value = result
    notice.value = '已辨識，請確認線索、日期與時區。已填欄位保留原值。'
  })
}

const prefixError = computed(() => {
  const { traceId, tracePrefix } = form.value.clues
  if (!tracePrefix) return ''
  if (!/^(?:\S{6}|\S{8})$/u.test(tracePrefix)) return '請輸入六或八碼，不含空白。'
  return traceId && !traceId.startsWith(tracePrefix) ? '前綴與完整追蹤碼不符。' : ''
})
const occurred = computed(() => {
  const value = form.value.clues.occurredAt
  if (!value) return ''
  const at = Date.parse(value)
  if (Number.isNaN(at)) return '看不懂這個時間，請用下方按鈕選擇，或輸入如 2026-12-23T14:03:00+08:00。'
  return at > Date.now() + 60000 ? '這個時間在未來，請確認日期。' : ''
})
function pick(event: Event) {
  const at = new Date((event.target as HTMLInputElement).value)
  if (!Number.isNaN(at.getTime())) form.value.clues.occurredAt = stamp(at)
}
const picked = computed(() => {
  const at = new Date(form.value.clues.occurredAt ?? '')
  return Number.isNaN(at.getTime()) ? '' : stamp(at).slice(0, 16)
})
const canSubmit = computed(() => form.value.description || Object.values(form.value.clues).some(Boolean))

// The same content keeps its key, so a retry after a lost answer cannot create a second record.
async function send<T>(path: string, input: Intake & { draftId?: string }, signal: AbortSignal,
  options: { version?: number; method?: string } = {}) {
  const body = serialize(input)
  const attempt = pending.get(path)
  const key = attempt?.body === body ? attempt.key : crypto.randomUUID()
  pending.set(path, { body, key })
  const result = await write<T>(path, JSON.parse(body), signal, { ...options, key })
  pending.delete(path)
  return result
}

async function saveDraft(signal: AbortSignal) {
  const draft = current.value
  // Attachments belong to the draft itself and are chosen again when the case is created.
  const input = { ...form.value, attachmentIds: undefined }
  current.value = await send<Draft>(draft ? '/drafts/' + encodeURIComponent(draft.id) : '/drafts', input, signal,
    { version: draft?.version, method: draft ? 'PUT' : 'POST' })
  baseline.value = serialize(form.value)
}

function save() {
  notice.value = ''
  void run(async signal => {
    await saveDraft(signal)
    notice.value = '草稿已儲存。'
    await reloadDrafts()
  })
}

async function attach(chosen: File[]) {
  if (!current.value) {
    notice.value = ''
    if (prefixError.value) {
      error.value = '請先修正追蹤碼前綴，再重新選擇檔案。'
      return
    }
    await run(async signal => {
      await saveDraft(signal)
      notice.value = '已自動儲存草稿，附件會跟著草稿保留。'
      void reloadDrafts()
    })
    if (!current.value) {
      if (error.value) error.value += '附件尚未上傳，請再選擇一次。'
      return
    }
  }
  files.add(chosen, current.value.id)
}

function choose(id: string, event: Event) {
  if ((event.target as HTMLInputElement).checked) excluded.value.delete(id)
  else excluded.value.add(id)
}

function adopt(key: keyof Clues, value: string) {
  form.value.clues[key] = value
}

function quickSubmit(event: KeyboardEvent) {
  // Enter also ends the composition of Chinese text.
  if (event.isComposing) return
  event.preventDefault()
  if (canSubmit.value && !prefixError.value && !busy.value) submit()
}

function submit() {
  if (uploading.value) return
  notice.value = ''
  void run(async signal => {
    const draftId = current.value?.id
    try {
      receipt.value = await send<Receipt>('/cases', {
        ...form.value, draftId, attachmentIds: attachmentIds.value.length ? attachmentIds.value : undefined,
      }, signal)
    } catch (cause) {
      if (draftId && cause instanceof HttpError && cause.code === 'unknown_attachment') {
        const draft = await json<Draft>('/drafts/' + encodeURIComponent(draftId), { signal })
        files.reset(draft.attachments)
      }
      throw cause
    }
    files.reset()
    await reloadDrafts()
  })
}
restore()
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">新增報案</h1></div>
  <section v-if="receipt" class="ds-panel" role="status">
    <h2>已受理 · <RouterLink :to="'/cases/' + receipt.record.id">{{ receipt.record.number }}</RouterLink></h2>
    案件處理 {{ statuses[receipt.record.status] }}　自動調查 {{ progress[receipt.record.progress] }}
    <p>下一步　{{ receipt.nextStep }}</p>
    <ElButton type="primary" @click="load()">受理下一件</ElButton>
  </section>
  <section v-else class="ds-panel desk intake-form">
    <form autocomplete="off" @submit.prevent="submit" @keydown.ctrl.enter="quickSubmit" @keydown.meta.enter="quickSubmit">
      <fieldset :disabled="busy">
        <div class="columns">
          <div>
            <h2>快速受理</h2>
            <p class="hint">描述操作與結果即可建案，線索可稍後補充。</p>
            <div class="pair">
            <label>發生系統
              <select v-model="form.systemId">
                <option :value="undefined">尚未確認</option>
                <option v-for="s in directory.systems" :key="s.id" :value="s.id">{{ s.name }}</option>
              </select>
            </label>
            <label>優先級<select v-model="form.priority">
              <option :value="undefined">預設</option>
              <option v-for="p in priorities" :key="p">{{ p }}</option>
            </select></label>
            </div>
            <p v-if="directory.error" role="alert">{{ directory.error }} <ElButton @click="directory.refresh()">重新載入</ElButton></p>
            <label>操作描述<textarea v-model.trim="form.description" rows="3" placeholder="使用者做了什麼？發生什麼事？" /></label>
            <label>錯誤訊息<textarea v-model.trim="form.clues.message" maxlength="8192" rows="3" @input="suggestions = {}" /></label>
            <ElButton :disabled="!form.clues.message" @click="parse">辨識訊息</ElButton>
            <details>
              <summary>補充聯絡資訊與外部編號</summary>
              <label>聯絡資訊<input v-model.trim="form.contact"></label>
              <label>外部編號<input v-model.trim="form.externalRef"></label>
            </details>
          </div>
          <div>
            <h2>調查線索</h2>
            <p class="hint">有追蹤碼前綴時，請一併填寫事發時間。</p>
            <div v-for="key in primaryClues" :key="key">
            <label>{{ clueLabels[key] }}
              <input v-model.trim="form.clues[key]" :placeholder="key === 'occurredAt' ? '2026-12-23T14:03:00+08:00' : key === 'tracePrefix' ? '六碼或八碼' : ''">
              <span v-if="key === 'tracePrefix' && prefixError" role="alert">{{ prefixError }}</span>
              <span v-if="suggestions[key] && suggestions[key] !== form.clues[key]">辨識值　{{ suggestions[key] }}</span>
            </label>
            <template v-if="key === 'occurredAt'">
              <div class="when">
                <ElButton @click="form.clues.occurredAt = stamp()">剛剛發生</ElButton>
                <input type="datetime-local" aria-label="以日曆選擇時間" :value="picked" @change="pick">
                <span v-if="picked && !occurred">{{ moment(form.clues.occurredAt!) }}</span>
              </div>
              <p v-if="occurred" class="check">{{ occurred }}</p>
            </template>
            </div>
            <details :open="otherClues.some(key => !!form.clues[key] || !!suggestions[key])">
              <summary>其他線索與原始時間</summary>
              <label v-for="key in otherClues" :key="key">{{ clueLabels[key] }}
                <input v-model.trim="form.clues[key]">
                <span v-if="suggestions[key] && suggestions[key] !== form.clues[key]">辨識值　{{ suggestions[key] }}</span>
              </label>
            </details>
          </div>
        </div>
        <h2 class="files">附件</h2>
        <AttachmentPanel :files="files" writable :disabled="busy" @add="attach">
          <template #item="{ item }">
            <label v-if="usable(item.state)" class="include">
              <input type="checkbox" :checked="!excluded.has(item.id)" @change="choose(item.id, $event)"> 隨案件送出
            </label>
            <p v-if="excluded.has(item.id)">受理後會刪除這個附件。</p>
            <p v-if="item.state === 'scanning'">不必等候掃描，可先受理。</p>
            <RecognitionPanel v-if="item.state === 'available'" :attachment="item" :current="form.clues" @adopt="adopt" />
          </template>
        </AttachmentPanel>
        <p v-if="notice" role="status">{{ notice }}</p>
        <p v-if="uploading" role="status">附件上傳中，完成後即可受理。</p>
        <p v-if="error" role="alert">{{ error }}</p>
        <div class="actions submit-row">
          <ElButton v-if="dirty" text @click="clear">清空內容</ElButton>
          <ElButton :disabled="!!prefixError" @click="save">儲存草稿</ElButton>
          <ElButton native-type="submit" type="primary" :disabled="!canSubmit || !!prefixError || uploading">
            {{ form.clues.traceId || form.clues.occurredAt ? '受理並調查' : '受理' }}
          </ElButton>
        </div>
      </fieldset>
    </form>
  </section>
  <section class="ds-panel">
    <h2>我的草稿</h2>
    <p v-if="receipt && error" role="alert">{{ error }}</p>
    <p v-if="draftError" role="alert">{{ draftError }} <ElButton @click="reloadDrafts()">重新載入</ElButton></p>
    <p v-else-if="!drafts">正在載入草稿…</p>
    <p v-else-if="!drafts.length">尚無草稿</p>
    <div v-for="d in drafts" :key="d.id" class="actions">
      <span>{{ (d.input.description || d.input.clues?.message || d.id).slice(0, 48) }} · 第 {{ d.version }} 版</span>
      <ElButton :disabled="busy" @click="resume(d.id)">{{ current?.id === d.id ? '重新載入草稿' : '接續草稿' }}</ElButton>
      <ElButton :disabled="busy" @click="discard(d)">捨棄草稿</ElButton>
    </div>
  </section>
</template>

<style scoped>
.columns { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr)); gap: 28px; }
.actions { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin-top: 18px; overflow-wrap: anywhere; }
.files { margin-top: 16px; }
.include { margin: 6px 0 0; font-weight: 400; }
summary { cursor: pointer; margin-top: 18px; }
.hint { margin:0; color:var(--muted); font-size:14px; }
.pair { display:grid; grid-template-columns:minmax(0,2fr) minmax(95px,1fr); gap:14px; }
.columns>div { min-width:0; }
.columns label { margin-top:12px; font-size:14px; }
.columns h2 { margin-bottom:4px; }
summary { color:var(--accent); }
.when { display:flex; flex-wrap:wrap; align-items:center; gap:8px; margin-top:6px; color:var(--muted); font-size:14px; }
.when input { width:auto; margin:0; height:40px; }
.when .el-button { height:40px; }
.check { margin:6px 0 0; color:var(--warn); font-size:14px; }
.submit-row { justify-content:flex-end; margin-top:8px; }
@media(min-width:1000px){.columns>div+div { border-left:1px solid var(--line); padding-left:28px; }}
</style>
