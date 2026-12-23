<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { ElButton } from 'element-plus'
import { api, HttpError, json } from './api'
import { clueLabels, priorities, progress, statuses, useOperation, write,
  type Clues, type Draft, type Intake, type Page, type Receipt } from './desk'
import { useResource } from './useResource'

const { data: systems, error: systemError, run: reloadSystems } = useResource(api.systems)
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
const { busy, error, run } = useOperation()
const form = ref<Intake & { clues: Clues }>({ clues: {} })
const current = shallowRef<Draft>()
const receipt = shallowRef<Receipt>()
const notice = shallowRef('')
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
  receipt.value = undefined
  error.value = notice.value = ''
  pending.clear()
}

function resume(id: string) {
  if (serialize(form.value) !== baseline.value && !receipt.value && !window.confirm('以已儲存的草稿取代目前輸入？')) return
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
const canSubmit = computed(() => form.value.description || Object.values(form.value.clues).some(Boolean))

function submit(save: boolean) {
  notice.value = ''
  void run(async signal => {
    const draft = current.value
    const path = save ? draft ? '/drafts/' + encodeURIComponent(draft.id) : '/drafts' : '/cases'
    const payload = { ...form.value, draftId: save ? undefined : draft?.id }
    const body = serialize(payload)
    const attempt = pending.get(path)
    const key = attempt?.body === body ? attempt.key : crypto.randomUUID()
    pending.set(path, { body, key })
    if (save) {
      current.value = await write<Draft>(path, JSON.parse(body), signal, {
        key, version: draft?.version, method: draft ? 'PUT' : 'POST',
      })
      baseline.value = serialize(form.value)
      notice.value = '草稿已儲存。'
    } else {
      receipt.value = await write<Receipt>(path, JSON.parse(body), signal, { key })
    }
    pending.delete(path)
    await reloadDrafts()
  })
}
</script>

<template>
  <small>INTAKE</small>
  <h1>新增報案</h1>
  <section v-if="receipt" role="status">
    <h2>已受理 · <RouterLink :to="'/cases/' + receipt.record.id">{{ receipt.record.number }}</RouterLink></h2>
    案件處理 {{ statuses[receipt.record.status] }}　自動調查 {{ progress[receipt.record.progress] }}
    <p>下一步　{{ receipt.nextStep }}</p>
    <ElButton type="primary" @click="load()">受理下一件</ElButton>
  </section>
  <section v-else class="desk">
    <form autocomplete="off" @submit.prevent="submit(false)">
      <fieldset :disabled="busy">
        <div class="columns">
          <div>
            <h2>快速受理</h2>
            <label>發生系統
              <select v-model="form.systemId">
                <option :value="undefined">尚未確認</option>
                <option v-for="s in systems" :key="s.id" :value="s.id">{{ s.name }}</option>
              </select>
            </label>
            <p v-if="systemError" role="alert">{{ systemError }} <ElButton @click="reloadSystems()">重新載入</ElButton></p>
            <label>操作描述<textarea v-model.trim="form.description" rows="4" placeholder="使用者做了什麼？發生什麼事？" /></label>
            <label>錯誤訊息<textarea v-model.trim="form.clues.message" maxlength="8192" rows="4" @input="suggestions = {}" /></label>
            <ElButton :disabled="!form.clues.message" @click="parse">辨識訊息</ElButton>
            <label>優先級<select v-model="form.priority">
              <option :value="undefined">預設</option>
              <option v-for="p in priorities" :key="p">{{ p }}</option>
            </select></label>
            <details>
              <summary>補充聯絡資訊與外部編號</summary>
              <label>聯絡資訊<input v-model.trim="form.contact"></label>
              <label>外部編號<input v-model.trim="form.externalRef"></label>
            </details>
          </div>
          <div>
            <h2>確認辨識結果</h2>
            <p v-if="!form.clues.traceId && !form.clues.occurredAt">可先用描述受理，稍後補上追蹤碼與事發時間。</p>
            <label v-for="(label, key) in clueLabels" :key="key">{{ label }}
              <input v-model.trim="form.clues[key]" :placeholder="key === 'occurredAt' ? '2026-12-23T14:03:00+08:00' : ''">
              <span v-if="key === 'tracePrefix' && prefixError" role="alert">{{ prefixError }}</span>
              <span v-if="suggestions[key] && suggestions[key] !== form.clues[key]">辨識值　{{ suggestions[key] }}</span>
            </label>
          </div>
        </div>
        <p v-if="notice" role="status">{{ notice }}</p>
        <p v-if="error" role="alert">{{ error }}</p>
        <div class="actions">
          <ElButton :disabled="!!prefixError" @click="submit(true)">儲存草稿</ElButton>
          <ElButton native-type="submit" type="primary" :disabled="!canSubmit || !!prefixError">
            {{ form.clues.traceId || form.clues.occurredAt ? '受理並調查' : '受理' }}
          </ElButton>
        </div>
      </fieldset>
    </form>
  </section>
  <section>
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
summary { cursor: pointer; margin-top: 18px; }
</style>
