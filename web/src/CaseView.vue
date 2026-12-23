<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ElButton } from 'element-plus'
import { HttpError, json } from './api'
import { useSession } from './session'
import { actions, fields, incidentList, progress, repairs, resource, statuses,
  type Action, type CaseDetail, type Clues, type Incident, type Investigation } from './detail'
import { useDetail } from './useDetail'

const route = useRoute()
const session = useSession()
const id = computed(() => String(route.params.id))
const path = computed(() => resource('/cases', id.value))
const tab = shallowRef('case')
const operation = reactive({ action: '' as Action | '', reason: '', teamId: '', ownerId: '', priority: 'P3' })
const supplement = reactive({ clues: {} as Clues, reason: '', candidateId: '', previousRunId: '' })
const reply = reactive({ body: '', confirmed: false, channel: 'phone', contactedAt: '' })
const format = (value?: string) => value ? new Date(value).toLocaleString('zh-TW', { hour12: false }) : '未設定'
const prefixPattern = String.raw`(?:\S{6}|\S{8})`
const eventNames: Record<string, string> = { ...actions, reply: '實際回覆', received: '受理', supplement: '補件' }

function resetAction() {
  Object.assign(operation, { action: '', reason: '', teamId: '', ownerId: '', priority: 'P3' })
}
function resetClues() {
  Object.assign(supplement, { clues: {}, reason: '', candidateId: '', previousRunId: '' })
}
function resetReply() {
  Object.assign(reply, { body: '', confirmed: false, channel: 'phone', contactedAt: '' })
}

async function load(signal: AbortSignal) {
  const base = path.value
  const detail = await json<CaseDetail>(base, { signal })
  const { runId } = detail.record
  let incomplete = false
  async function optional<T>(request: Promise<T>) {
    try { return await request } catch (cause) {
      if (signal.aborted || cause instanceof HttpError && [401, 403].includes(cause.status)) throw cause
      incomplete = true
    }
  }
  const [run, suggestions, linked] = await Promise.all([
    runId ? optional(json<Investigation>(resource(base + '/investigations', runId), { signal })) : undefined,
    optional(incidentList(base + '/incident-suggestions', signal)),
    Promise.all((detail.incidentIds ?? []).map(item => optional(json<Incident>(resource('/incidents', item), { signal })))),
  ])
  return { detail, run, incomplete, suggestions: suggestions?.filter(item => !detail.incidentIds?.includes(item.id)),
    linked: linked.filter((item): item is Incident => !!item) }
}

const { data, busy, error, notice, reload, save } = useDetail(() => id.value, load, () => {
  resetAction()
  resetClues()
  resetReply()
  tab.value = 'case'
})
const detail = computed(() => data.value?.detail)
const record = computed(() => detail.value?.record)
const assessment = computed(() => data.value?.run?.assessment ?? detail.value?.assessment)
const current = computed(() => data.value?.run?.run.progress ?? record.value?.progress)
const available = computed(() => Object.keys(actions).filter(key => detail.value?.allowedActions.includes(key)) as Action[])
const assign = computed(() => ['assign', 'transfer'].includes(operation.action))
const canReply = computed(() => detail.value?.allowedActions.includes('reply'))
const engineer = computed(() => session.user?.roles.some(role => role === 'engineer' || role === 'engineering_lead'))
const editing = shallowRef(false)
const active = computed(() => record.value?.status !== 'closed')
const hasDraft = computed(() => !!(operation.action || operation.reason || reply.body || reply.contactedAt ||
  supplement.reason || supplement.candidateId || Object.values(supplement.clues).some(Boolean)))

watch(data, value => {
  if (!value) {
    editing.value = false
    reply.confirmed = false
    return
  }
  if (!supplement.candidateId) return
  if (supplement.previousRunId !== value.detail.record.runId || current.value !== 'awaiting_candidate' ||
    !value.run?.candidates.some(candidate => candidate.id === supplement.candidateId)) {
    supplement.candidateId = supplement.previousRunId = ''
    notice.value += ' 原候選已失效，請重新確認調查結果。'
  }
})

watch([data, busy, hasDraft, editing], (_, __, cleanup) => {
  if (!editing.value && !busy.value && !hasDraft.value && !error.value && ['searching', 'verifying', 'analyzing'].includes(current.value ?? '')) {
    const timer = window.setTimeout(reload, 5000)
    cleanup(() => window.clearTimeout(timer))
  }
}, { immediate: true })

function act() {
  const { action, reason, teamId, ownerId, priority } = operation
  if (!action || !available.value.includes(action)) return
  void save(path.value + '/actions', {
    action, reason: reason || undefined, ...(assign.value && { teamId, ownerId: ownerId || undefined }),
    ...(action === 'reprioritize' && { priority }),
  }, record.value!.version, resetAction)
}

function investigate() {
  const { candidateId, previousRunId, reason } = supplement
  const clues = Object.fromEntries(Object.entries(supplement.clues).filter(([, value]) => value))
  if (clues.occurredAt) clues.occurredAt = new Date(clues.occurredAt).toISOString()
  if (!candidateId && !Object.keys(clues).length) {
    error.value = '請提供至少一項線索或確認候選。'
    return
  }
  if (candidateId && previousRunId !== record.value?.runId) {
    error.value = '調查已更新，請重新選擇候選。'
    return
  }
  void save(path.value + '/investigations', {
    reason, previousRunId: record.value?.runId, candidateId: candidateId || undefined,
    clues: Object.keys(clues).length ? clues : undefined,
  }, record.value!.version, resetClues)
}

function useSuggestion(body?: string) {
  if (!body) return
  reply.body = body
  reply.confirmed = false
  tab.value = 'work'
}

function useCurrentTime() {
  const now = new Date()
  reply.contactedAt = new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 23)
  reply.confirmed = false
}

function logReply() {
  if (!reply.confirmed || !reply.body.trim()) return
  void save(path.value + '/replies', {
    ...reply, contactedAt: new Date(reply.contactedAt).toISOString(),
  }, record.value!.version, resetReply)
}
</script>

<template>
  <div class="detail">
    <div class="bar">
      <RouterLink to="/">返回工作台</RouterLink>
      <ElButton :disabled="busy" @click="reload()">重新載入</ElButton>
    </div>
    <p v-if="notice" role="status">{{ notice }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="busy && !data" role="status">正在讀取案件…</p>
    <template v-if="data && detail && record && current">
      <small>{{ record.number }} · {{ record.priority }} · 版本 {{ record.version }}</small>
      <h1>{{ record.summary }}</h1>
      <p><strong>案件處理　{{ statuses[record.status] }}</strong>　｜　自動調查　{{ progress[current] }}</p>
      <p>承辦　{{ record.ownerId || '待認領' }}　團隊　{{ record.teamId || '未分派' }}　系統　{{ record.systemId || '未指定' }}</p>
      <p>首次回應期限　{{ record.firstReplyDue ? format(record.firstReplyDue) : '已回覆' }}　處理期限　{{ record.resolutionDue ? format(record.resolutionDue) : '已解決' }}</p>
      <p v-if="data.incomplete" role="alert">部分調查或異常資料暫時無法讀取，請重新載入。</p>
      <div class="tabs">
        <button :aria-pressed="tab === 'case'" @click="tab = 'case'">案件與歷程</button>
        <button :aria-pressed="tab === 'work'" @click="tab = 'work'">處理與回覆</button>
      </div>
      <div class="columns" @focusin="editing = true" @focusout="editing = false">
        <div :class="{ hidden: tab !== 'case' }">
          <section>
            <small>下一步</small>
            <h2>{{ detail.nextStep }}</h2>
            <p v-if="data.run && data.run.nextStep !== detail.nextStep">{{ data.run.nextStep }}</p>
            <p v-for="q in assessment?.questions" :key="q">待補問　{{ q }}</p>
            <template v-if="assessment">
              <h2>{{ assessment.preliminary ? '初步研判' : '研判摘要' }}</h2>
              <p>{{ assessment.summary }}</p>
              <p v-if="assessment.possibleSystem">可能異常系統　{{ assessment.possibleSystem }}</p>
              <ul><li v-for="step in assessment.nextSteps" :key="step">{{ step }}</li></ul>
            </template>
            <details>
              <summary>受理資料 · {{ format(record.receivedAt) }}</summary>
              <p>{{ detail.intake?.description }}</p>
              <p v-if="detail.intake?.contact">聯絡資訊　{{ detail.intake.contact }}</p>
              <p v-for="(value, key) in detail.intake?.clues" :key="key">{{ fields[key] }}　{{ value }}</p>
              <p v-if="detail.intake?.externalRef">外部編號　{{ detail.intake.externalRef }}</p>
              <p v-if="detail.intake?.attachmentIds?.length">附件　{{ detail.intake.attachmentIds.join('、') }}</p>
            </details>
          </section>
          <section>
            <h2>系統異常</h2>
            <RouterLink v-if="engineer" :to="{ path: '/incidents', query: { caseId: record.id } }">
              選擇異常以關聯本案
            </RouterLink>
            <article v-for="item in data.linked" :key="item.id">
              <RouterLink :to="{ path: '/incidents', query: { id: item.id } }">{{ item.title }}</RouterLink> · {{ repairs[item.status] }}
              <p>{{ item.cause }} {{ item.progress }}</p>
              <p v-if="item.suggestedReply">建議回覆　{{ item.suggestedReply }}</p>
              <ElButton v-if="item.suggestedReply && canReply && active" :disabled="busy"
                @click="useSuggestion(item.suggestedReply)">帶入異常建議回覆</ElButton>
            </article>
            <p v-if="!data.linked.length && !data.suggestions?.length && !data.incomplete">尚無關聯或建議。</p>
            <p v-for="item in data.suggestions" :key="item.id">可能相關 ·
              <RouterLink :to="{ path: '/incidents', query: { id: item.id, caseId: record.id } }">{{ item.title }}</RouterLink>
              · 待工程師確認
            </p>
          </section>
          <section>
            <h2>處理與回覆歷程</h2>
            <p v-if="!detail.events.length">尚無紀錄。</p>
            <article v-for="(event, i) in detail.events" :key="i">
              <time>{{ format(event.at) }} · {{ event.actorId || '系統' }}</time>
              <div><b>{{ eventNames[event.action] || event.action }}</b>
                {{ event.from && statuses[event.from] }} {{ event.to && '→ ' + statuses[event.to] }}</div>
              <div>{{ event.reason }}</div><div>{{ event.note }}</div>
            </article>
          </section>
        </div>
        <div :class="{ hidden: tab !== 'work' }">
          <section v-if="available.length || operation.action">
            <h2>案件操作</h2>
            <form @submit.prevent="act">
              <fieldset :disabled="busy">
                <p v-if="operation.action && !available.includes(operation.action)" role="alert">原操作已無法執行，請重新選擇。</p>
                <label>操作<select v-model="operation.action" required>
                  <option value="">選擇操作</option>
                  <option v-for="key in available" :key="key" :value="key">{{ actions[key] }}</option>
                </select></label>
                <template v-if="assign">
                  <label>團隊代碼<input v-model.trim="operation.teamId" required /></label>
                  <label>承辦人識別碼（選填）<input v-model.trim="operation.ownerId" /></label>
                </template>
                <label v-if="operation.action === 'reprioritize'">優先級<select v-model="operation.priority">
                  <option v-for="n in 4" :key="n">P{{ n }}</option>
                </select></label>
                <label>原因或處理結果<textarea v-model.trim="operation.reason" :required="['close','reopen','return'].includes(operation.action)" /></label>
                <ElButton type="primary" native-type="submit" :disabled="busy || !operation.action || !available.includes(operation.action)">確認操作</ElButton>
              </fieldset>
            </form>
          </section>
          <section v-if="active && canReply">
            <h2>客服回覆</h2>
            <p v-if="assessment?.suggestedReply">{{ assessment.suggestedReply }}</p>
            <ElButton v-if="assessment?.suggestedReply" :disabled="busy"
              @click="useSuggestion(assessment?.suggestedReply)">帶入建議回覆</ElButton>
            <form @submit.prevent="logReply">
              <fieldset :disabled="busy">
                <label>實際回覆內容<textarea v-model="reply.body" rows="5" required @input="reply.confirmed = false" /></label>
                <label>聯絡管道<select v-model="reply.channel" @change="reply.confirmed = false">
                  <option value="phone">電話</option><option value="email">電子郵件</option>
                  <option value="external">外部系統</option><option value="in_person">當面</option>
                </select></label>
                <label>實際聯絡時間<input v-model="reply.contactedAt" type="datetime-local" step="any" required @input="reply.confirmed = false" /></label>
                <ElButton @click="useCurrentTime">帶入目前時間</ElButton>
                <label><input v-model="reply.confirmed" type="checkbox" required /> 已實際聯絡並確認回覆內容</label>
                <ElButton type="primary" native-type="submit" :disabled="busy || !reply.confirmed || !reply.body.trim()">記錄回覆</ElButton>
              </fieldset>
            </form>
          </section>
          <section v-if="active && session.canWrite && record.status !== 'resolved'">
            <h2>補件與確認候選</h2>
            <p v-if="data.run">目前調查 · 第 {{ data.run.run.revision }} 版</p>
            <form @submit.prevent="investigate">
              <fieldset :disabled="busy">
                <label v-if="current === 'awaiting_candidate' && data.run?.candidates.length">候選操作
                  <select v-model="supplement.candidateId" @change="supplement.previousRunId = record?.runId || ''">
                    <option value="">僅補件</option>
                    <option v-for="item in data.run.candidates" :key="item.id" :value="item.id">
                      {{ format(item.at) }} · 相差 {{ item.offsetSeconds }} 秒 · {{ item.basis?.join('、') || item.id }}
                    </option>
                  </select>
                </label>
                <div class="clues">
                  <label v-for="(name, key) in fields" :key="key">{{ name }}
                    <input v-model.trim="supplement.clues[key]" :type="key === 'occurredAt' ? 'datetime-local' : 'text'"
                      :pattern="key === 'tracePrefix' ? prefixPattern : undefined" />
                  </label>
                </div>
                <label>補件原因<textarea v-model.trim="supplement.reason" required /></label>
                <ElButton type="primary" native-type="submit" :disabled="busy || !supplement.reason">送出調查</ElButton>
              </fieldset>
            </form>
          </section>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
.tabs { display: none; }
.clues { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(160px, 100%), 1fr)); gap: 0 12px; }
.clues label { margin: 6px 0; min-width: 0; }
article { white-space: pre-line; padding-block: 12px; border-top: 1px solid var(--line); }
time { color: var(--muted); font-size: .9rem; }
summary { cursor: pointer; color: var(--accent); }
@media (max-width: 960px) {
  .hidden { display: none; }
  .tabs { display: flex; margin-bottom: 12px; }
  button { flex: 1; font: inherit; padding: 10px; border: 0; color: inherit; background: var(--panel); }
  button[aria-pressed=true] { color: var(--accent); border-bottom: 3px solid; }
}
</style>
