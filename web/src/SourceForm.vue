<script setup lang="ts">
import { computed, reactive, shallowRef } from 'vue'
import { ElButton } from 'element-plus'
import { fieldNames, type SourceInput } from './useSources'

const { source, busy, error } = defineProps<{ source: SourceInput | null; busy: boolean; error: string }>()
const emit = defineEmits<{ save: [input: SourceInput]; cancel: [] }>()
const identifier = '[A-Za-z0-9._\\-]{1,128}'
const draft = reactive({
  name: source?.name ?? '',
  endpoint: source?.endpoint ?? '',
  environment: source?.environment ?? '',
  authMode: source?.authMode ?? 'none',
  credentialRef: source?.credentialRef ?? '',
  enabled: source?.enabled ?? true,
  entry: source?.entry ?? true,
  indices: source?.indices?.join(', ') ?? '',
  systemIds: source?.systemIds.join(', ') ?? '',
  services: source?.services?.join(', ') ?? '',
  timeZone: source?.timeZone ?? 'UTC',
  timeoutMs: source?.timeoutMs ?? 5000,
  maxHits: source?.maxHits ?? 100,
  fields: { ...source?.fields },
  traceScope: source?.traceScope ?? '',
  correlationFields: source?.correlationFields?.join(', ') ?? '',
})
const split = (text: string) => [...new Set(text.split(/[,，]/).map(item => item.trim()).filter(Boolean))]
const validation = shallowRef('')
const needsRef = computed(() => draft.authMode !== 'none')

function validEndpoint(value: string) {
  try {
    const url = new URL(value)
    const local = /^(localhost|127\.\d+\.\d+\.\d+|\[::1\])$/.test(url.hostname)
    return !url.username && !url.password && !/[?#]/.test(value) &&
      (url.protocol === 'https:' || (url.protocol === 'http:' && local))
  } catch {
    return false
  }
}

function submit() {
  const indices = split(draft.indices)
  const systemIds = split(draft.systemIds)
  const fields = Object.fromEntries(fieldNames.filter(key => draft.fields[key]).map(key => [key, draft.fields[key]]))
  if (!validEndpoint(draft.endpoint)) {
    validation.value = '端點須使用 HTTPS 或本機回送 HTTP，且不得包含帳密、查詢參數或片段。'
  } else if (!indices.length || !systemIds.length || systemIds.some(id => !new RegExp('^' + identifier + '$').test(id))) {
    validation.value = '至少填寫一個索引及一個有效的系統代碼。'
  } else if (!fields.timestamp || !(fields.traceId || fields.errorCode)) {
    validation.value = '請對照 timestamp，並至少填寫 traceId 或 errorCode。'
  } else {
    validation.value = ''
    emit('save', {
      ...draft, indices, systemIds, fields,
      services: split(draft.services),
      correlationFields: split(draft.correlationFields),
      traceScope: draft.traceScope || (source?.traceScope ? '' : undefined),
      credentialRef: needsRef.value ? draft.credentialRef : undefined,
    })
  }
}
</script>

<template>
  <section class="desk">
    <h2>{{ source ? '修改來源' : '新增來源' }}</h2>
    <p>端點、環境、索引及認證設定須符合本租戶的部署白名單。多筆資料請用逗號分隔。</p>
    <form autocomplete="off" @submit.prevent="submit">
      <fieldset :disabled="busy">
        <div class="grid">
          <label>來源名稱<input v-model.trim="draft.name" required /></label>
          <label>環境<input v-model.trim="draft.environment" :pattern="identifier" required /></label>
          <label>端點<input v-model.trim="draft.endpoint" type="url" required placeholder="https://logs.example.org" /></label>
          <label>索引或別名<input v-model.trim="draft.indices" required /></label>
          <label>認證方式
            <select v-model="draft.authMode">
              <option value="none">無認證</option>
              <option value="basic">Basic</option>
              <option value="bearer">Bearer</option>
              <option value="apiKey">API Key</option>
            </select>
          </label>
          <label v-if="needsRef">憑證參照<input v-model.trim="draft.credentialRef" :pattern="identifier"
            placeholder="僅填部署端參照名稱，勿輸入密鑰" required /></label>
        </div>
        <h3>查詢範圍</h3>
        <div class="grid">
          <label>系統代碼<input v-model.trim="draft.systemIds" required /></label>
          <label>服務<input v-model.trim="draft.services" /></label>
          <label>時區<input v-model.trim="draft.timeZone" required /></label>
          <label>逾時（毫秒）<input v-model.number="draft.timeoutMs" type="number" min="1" max="20000" required /></label>
          <label>筆數上限<input v-model.number="draft.maxHits" type="number" min="1" max="1000" required /></label>
          <label>Trace ID 共用範圍<input v-model.trim="draft.traceScope" :pattern="identifier" /></label>
          <label>關聯欄位<input v-model.trim="draft.correlationFields" placeholder="requestId, messageId" /></label>
        </div>
        <div class="flags">
          <label><input v-model="draft.entry" type="checkbox" /> 入口來源</label>
          <label><input v-model="draft.enabled" type="checkbox" /> 啟用來源</label>
        </div>
        <h3>欄位對照</h3>
        <p>填寫索引中的實際欄位名稱。timestamp 必填，traceId 和 errorCode 至少填一項。</p>
        <p>可選填執行結果（outcome）與訊息（message）。訊息遮罩後最多保留 300 字，兩欄均不供搜尋或關聯。</p>
        <p>可對照實例（instance）與建置產物（artifact）查證事發版本，並用符號（symbol）與操作（operation）查找程式位置。</p>
        <div class="grid">
          <label v-for="key in fieldNames" :key="key">{{ key }}
            <input v-model.trim="draft.fields[key]" :required="key === 'timestamp'" />
          </label>
        </div>
        <p v-if="validation || error" role="alert">{{ validation || error }}</p>
        <div class="actions">
          <ElButton type="primary" native-type="submit" :loading="busy">儲存來源</ElButton>
          <ElButton :disabled="busy" @click="emit('cancel')">取消</ElButton>
        </div>
      </fieldset>
    </form>
  </section>
</template>

<style scoped>
.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(230px, 100%), 1fr)); gap: 12px 20px; }
.grid label { margin: 0; min-width: 0; }
.flags { display: flex; flex-wrap: wrap; gap: 20px; }
.actions { margin-top: 24px; }
p { overflow-wrap: anywhere; }
p:not([role]) { color: var(--muted); }
</style>
