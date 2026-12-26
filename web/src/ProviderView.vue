<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import { ElButton } from 'element-plus'
import { json } from './api'
import { identifier, validEndpoint } from './endpoint'
import { useDetail } from './useDetail'

interface Provider {
  mode: 'llm' | 'a2a' | 'corgi'
  endpoint: string
  model?: string
  project?: string
  alias?: string
  credentialRef?: string
  timeoutMs: number
}
interface Settings { version: number; settings: { provider?: Provider } }

const modes = { llm: 'OpenAI 相容模型', a2a: 'A2A Agent', corgi: '經 Corgi 呼叫的 Agent' }
const empty = { mode: 'llm' as Provider['mode'], endpoint: '', model: '', project: '', alias: '', credentialRef: '', timeoutMs: 60000 }
const draft = reactive({ ...empty })
const dirty = shallowRef(false)
const validation = shallowRef('')

function restore(provider?: Provider) {
  Object.assign(draft, empty, provider)
  dirty.value = false
  validation.value = ''
}

const { data, busy, error, notice, savedMessage, reload, save } = useDetail(() => 'provider',
  signal => json<Settings>('/settings', { signal }), () => restore(), {
    400: '請核對管道欄位的格式。',
    422: '部署端尚未核准這組設定，輸入內容已保留。請核對各欄位是否與部署端核准的內容一致。',
  })
const current = computed(() => data.value?.settings.provider)
const rows = computed(() => {
  const p = current.value
  return p ? [
    ['管道', modes[p.mode]], ['端點', p.endpoint], ['模型', p.model], ['專案', p.project], ['Agent 別名', p.alias],
    ['憑證參照', p.credentialRef || '未使用'], ['逾時', p.timeoutMs + ' 毫秒'],
  ].filter(([, value]) => value) : []
})

// A reload after a conflict must not replace what the administrator typed.
watch(current, provider => {
  if (provider && !dirty.value) restore(provider)
})

function submit() {
  if (!data.value) return
  validation.value = validEndpoint(draft.endpoint) ? '' : '端點須使用 HTTPS 或本機回送 HTTP，且不得包含帳密、查詢參數或片段。'
  if (validation.value) return
  const { mode, endpoint, model, project, alias, credentialRef, timeoutMs } = draft
  const provider: Provider = {
    mode, endpoint, timeoutMs, credentialRef: credentialRef || undefined,
    ...(mode === 'llm' && { model }), ...(mode === 'corgi' && { project, alias }),
  }
  void save('/settings', { provider }, data.value.version, () => { dirty.value = false }, 'PATCH')
}

function disable() {
  if (!data.value || !window.confirm('確定停用分析管道？新的調查將不再送往外部分析。')) return
  void save('/settings', { provider: null }, data.value.version, () => {}, 'PATCH')
}
</script>

<template>
  <h1>分析管道</h1>
  <p v-if="notice" class="flash" :class="{ success: notice === savedMessage }" role="status">{{ notice }}</p>
  <p v-if="validation || error" role="alert">{{ validation || error }}</p>
  <section aria-labelledby="provider-current">
    <div class="bar">
      <h2 id="provider-current">目前設定</h2>
      <ElButton :disabled="busy" @click="reload()">重新載入</ElButton>
    </div>
    <template v-if="data">
      <p><strong>{{ current ? '已啟用' : '已停用' }}</strong></p>
      <dl v-if="current">
        <div v-for="[name, value] in rows" :key="name"><dt>{{ name }}</dt><dd>{{ value }}</dd></div>
      </dl>
      <ElButton v-if="current" type="danger" plain :disabled="busy" @click="disable">停用分析管道</ElButton>
    </template>
    <p v-else-if="busy" role="status">正在載入設定…</p>
    <ul>
      <li>每個租戶只使用一種管道。分析失敗時保留已取得的證據，不會自動轉送其他管道。</li>
      <li>停用後，案件處理、日誌調查與事件時間線照常可用。</li>
    </ul>
  </section>
  <section class="desk" aria-labelledby="provider-edit">
    <h2 id="provider-edit">{{ current ? '修改管道' : '設定管道' }}</h2>
    <p>除逾時外，所有欄位都須與部署端核准的內容完全相同。儲存後即啟用。</p>
    <form autocomplete="off" @submit.prevent="submit" @input="dirty = true">
      <fieldset :disabled="busy">
        <div class="grid">
          <label>管道類型
            <select v-model="draft.mode">
              <option v-for="(name, key) in modes" :key="key" :value="key">{{ name }}</option>
            </select>
          </label>
          <label>端點<input v-model.trim="draft.endpoint" type="url" required placeholder="https://analysis.example.org" /></label>
          <label v-if="draft.mode === 'llm'">模型<input v-model.trim="draft.model" required /></label>
          <template v-if="draft.mode === 'corgi'">
            <label>專案<input v-model.trim="draft.project" :pattern="identifier" required placeholder="Corgi 的 Project ID，勿填 slug" /></label>
            <label>Agent 別名<input v-model.trim="draft.alias" :pattern="identifier" required /></label>
          </template>
          <label>憑證參照{{ draft.mode === 'corgi' ? '' : '（選填）' }}<input v-model.trim="draft.credentialRef" :pattern="identifier"
            :required="draft.mode === 'corgi'" placeholder="僅填部署端參照名稱，勿輸入密鑰" /></label>
          <label>逾時（毫秒）<input v-model.number="draft.timeoutMs" type="number" min="1" max="600000" required /></label>
        </div>
        <div class="actions">
          <ElButton type="primary" native-type="submit" :disabled="!data" :loading="busy">儲存並啟用</ElButton>
          <ElButton v-if="dirty" @click="restore(current)">捨棄修改</ElButton>
        </div>
      </fieldset>
    </form>
  </section>
</template>

<style scoped>
.bar { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 8px; }
.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(230px, 100%), 1fr)); gap: 12px 20px; }
.grid label { margin: 0; min-width: 0; }
.actions { margin-top: 24px; }
dl { margin: 0 0 16px; }
dl div { display: flex; flex-wrap: wrap; gap: 4px 16px; padding: 6px 0; border-bottom: 1px solid var(--line); }
dt { min-width: 7rem; color: var(--muted); }
dd { margin: 0; overflow-wrap: anywhere; }
ul { margin-bottom: 0; padding-left: 20px; color: var(--muted); }
</style>
