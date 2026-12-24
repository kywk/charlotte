<script setup lang="ts">
import { computed, nextTick, onScopeDispose, reactive, ref, shallowRef, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'
import { ElButton } from 'element-plus'
import { HttpError, json } from './api'
import { countdown, moment, useNow } from './clock'
import { useDesk } from './desk'
import { useDirectory } from './directory'
import { useSession } from './session'
import { actions, fields, incidentList, progress, providerStates, repairs, resource, statuses,
  type Action, type CaseDetail, type Clues, type Incident, type Investigation } from './detail'
import UiIcon from './UiIcon.vue'
import FaultPanel from './FaultPanel.vue'
import PagePanel from "./PagePanel.vue"
import type { FaultGraph } from './fault'
import EvidenceView from './EvidenceView.vue'
import CoverageView from './CoverageView.vue'
import AttachmentPanel from './AttachmentPanel.vue'
import ProposalForm from './ProposalForm.vue'
import { audiences, emptyProposal, type Article } from './knowledge'
import { useAttachments } from './useAttachments'
import { useDetail } from './useDetail'
import { useUnsaved } from './useUnsaved'

const route = useRoute()
const session = useSession()
const desk = useDesk()
const directory = useDirectory()
const now = useNow()
void directory.refresh()
const id = computed(() => String(route.params.id))
const path = computed(() => resource('/cases', id.value))
const tab = shallowRef('case')
const operation = reactive({ action: '' as Action | '', reason: '', teamId: '', ownerId: '', priority: 'P3' })
const supplement = reactive({ clues: {} as Clues, reason: '', candidateId: '', previousRunId: '' })
const retry = reactive({ sourceId: '', reason: '', runId: '' })
function resetRetry() {
  Object.assign(retry, { sourceId: '', reason: '', runId: '' })
}
const reply = reactive({ body: '', confirmed: false, channel: 'phone', contactedAt: '' })
const files = useAttachments('caseId')
const proposal = ref(emptyProposal())
const proposed = shallowRef('')
const format = (value?: string) => value ? new Date(value).toLocaleString('zh-TW', { hour12: false }) : '未設定'
const prefixPattern = String.raw`(?:\S{6}|\S{8})`
const eventNames: Record<string, string> = {
  ...actions, reply: '實際回覆', received: '受理', supplement: '補件',
  select_candidate: '確認候選', retry_sources: '重試缺漏來源',
}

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
  const [run, suggestions, linked, graph] = await Promise.all([
    runId ? optional(json<Investigation>(resource(base + '/investigations', runId), { signal })) : undefined,
    optional(incidentList(base + '/incident-suggestions', signal)),
    Promise.all((detail.incidentIds ?? []).map(item => optional(json<Incident>(resource('/incidents', item), { signal })))),
    runId && detail.record.progress === 'completed' ? optional(json<FaultGraph>(base + '/fault-graph', { signal }).catch(e => {
      if (e instanceof HttpError && e.status === 404) return undefined
      throw e
    })) : undefined,
  ])
  return { detail, run, graph: graph?.runId === runId ? graph : undefined, incomplete, suggestions: suggestions?.filter(item => !detail.incidentIds?.includes(item.id)),
    linked: linked.filter((item): item is Incident => !!item) }
}

const { data, busy, error, notice, reload, refresh, save } = useDetail(() => id.value, load, refused => {
  if (refused) delete desk.replies[id.value]
  resetAction()
  resetClues()
  resetReply()
  resetRetry()
  files.reset()
  proposal.value = emptyProposal()
  proposed.value = ''
  tab.value = 'case'
}, {
  reason_required: '站點規定這個動作須填理由，請填寫後再送出。',
  invalid_article: '請填寫所有欄位。標題 200 字、其他欄位各 4,000 字以內。',
  invalid_audience: '找不到指定的團隊，請核對團隊代碼。',
  case_not_resolved: '案件已不是已解決或結案，暫時無法提出案例。',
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
const canPropose = computed(() => session.canWrite && ['resolved', 'closed'].includes(record.value?.status ?? ''))
const canInvestigate = computed(() => active.value && session.canWrite && record.value?.status !== 'resolved')
const running = computed(() => ['searching', 'verifying', 'analyzing'].includes(current.value ?? ''))
const stalled = computed(() => ['unknown', 'failed', 'cancelled'].includes(data.value?.run?.providerState ?? ''))
const gaps = computed(() => engineer.value ? [...new Set((data.value?.run?.coverage ?? [])
  .flatMap(phase => phase.sources ?? [])
  .filter(source => source.status !== 'complete' || source.truncated)
  .map(source => source.sourceId))] : [])
const hasDraft = computed(() => !!(operation.action || operation.reason || reply.body || reply.contactedAt ||
  retry.reason || retry.sourceId || supplement.reason || supplement.candidateId || Object.values(supplement.clues).some(Boolean)))

// Pending uploads survive a reload of the case.
watch(data, value => {
  if (value) files.merge(value.detail.attachments)
})
watch(data, (value, old) => {
  // What was confirmed must be the version on screen.
  if (value?.detail.record.version !== old?.detail.record.version) editing.value = reply.confirmed = false
  if (!value) return
  const kept = desk.replies[id.value]
  if (kept && canReply.value && active.value && !reply.body) {
    reply.body = kept
    delete desk.replies[id.value]
    notice.value = '已還原上次未送出的回覆，請確認後再記錄。'
  }
  if (retry.runId && (retry.runId !== value.detail.record.runId || !gaps.value.includes(retry.sourceId))) {
    resetRetry()
    notice.value += ' 來源缺口已更新，請重新確認。'
  }
  if (!supplement.candidateId) return
  if (supplement.previousRunId !== value.detail.record.runId || current.value !== 'awaiting_candidate' ||
    !value.run?.candidates.some(candidate => candidate.id === supplement.candidateId)) {
    supplement.candidateId = supplement.previousRunId = ''
    notice.value += ' 原候選已失效，請重新確認調查結果。'
  }
})

// A reply takes the longest to write. It is kept in memory when another page is opened.
function keepReply() {
  if (reply.body.trim()) desk.replies[id.value] = reply.body
}
onBeforeRouteLeave(keepReply)
onBeforeRouteUpdate(keepReply)
useUnsaved(() => hasDraft.value)

const hidden = shallowRef(document.hidden)
const visibility = () => { hidden.value = document.hidden }
document.addEventListener('visibilitychange', visibility)
onScopeDispose(() => document.removeEventListener('visibilitychange', visibility))
watch([data, busy, hasDraft, editing, hidden], (_, __, cleanup) => {
  if (!hidden.value && !editing.value && !busy.value && !hasDraft.value && !error.value && running.value) {
    const timer = window.setTimeout(refresh, 5000)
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

function retrySource() {
  const { sourceId, reason, runId } = retry
  if (!canInvestigate.value || running.value || !reason.trim() || !gaps.value.includes(sourceId) ||
    !record.value || runId !== record.value.runId || runId !== data.value?.run?.run.id) return
  void save(resource(path.value + '/investigations', runId) + '/retry',
    { sourceIds: [sourceId], reason }, record.value.version, resetRetry)
}

function investigate() {
  const { candidateId, previousRunId, reason } = supplement
  if (!canInvestigate.value || !record.value || !reason.trim()) return
  const endpoint = path.value + '/investigations'
  if (candidateId) {
    if (previousRunId !== record.value.runId || current.value !== 'awaiting_candidate' ||
      !data.value?.run?.candidates.some(item => item.id === candidateId)) {
      error.value = '調查已更新，請重新選擇候選。'
      return
    }
    return save(endpoint, { previousRunId, candidateId, reason }, record.value.version, resetClues)
  }
  const clues = Object.fromEntries(Object.entries(supplement.clues).filter(([, value]) => value))
  if (!Object.keys(clues).length) {
    error.value = '請提供至少一項線索或確認候選。'
    return
  }
  if (clues.occurredAt) clues.occurredAt = new Date(clues.occurredAt).toISOString()
  void save(endpoint, { reason, previousRunId: record.value.runId, clues }, record.value.version, resetClues)
}

function propose() {
  const { title, symptoms, confirmedCause, solution } = proposal.value
  void save('/knowledge', {
    caseId: id.value, title, symptoms, confirmedCause, solution, audiences: audiences(proposal.value),
  }, undefined, result => {
    proposed.value = (result as Article).id
    proposal.value = emptyProposal()
  })
}

function useSuggestion(body?: string) {
  tab.value = 'work'
  if (!body || reply.body.trim()) return
  reply.body = body
  reply.confirmed = false
}

async function goTo(target: string) {
  tab.value = 'work'
  await nextTick()
  const heading = document.getElementById(target)
  heading?.scrollIntoView({ block: 'start' })
  heading?.focus({ preventScroll: true })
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
      <RouterLink to="/"><UiIcon name="back" /> 返回工作台</RouterLink>
      <ElButton :aria-disabled="busy" @click="reload()">重新載入</ElButton>
    </div>
    <p v-if="notice" class="flash" role="status">{{ notice }}</p>
    <p v-if="error" class="flash" role="alert">{{ error }}</p>
    <p v-if="busy && !data" role="status">正在讀取案件…</p>
    <template v-if="data && detail && record && current">
      <div class="case-meta">
        <strong>{{ record.number }}</strong>
        <b :class="{ critical:record.priority==='P1' }">{{ record.priority }}</b>
        <b>{{ statuses[record.status] }}</b>
        <span>自動調查　{{ progress[current] }}</span>
        <span v-if="data.run?.providerState">AI 分析　{{ providerStates[data.run.providerState] }}</span>
        <span>版本 {{ record.version }}</span>
      </div>
      <h1>{{ record.summary }}</h1>
      <dl class="facts">
        <div><dt>承辦</dt><dd>{{ record.ownerId || '待認領' }}</dd></div>
        <div><dt>團隊</dt><dd>{{ directory.team(record.teamId) || '未分派' }}</dd></div>
        <div><dt>系統</dt><dd>{{ directory.system(record.systemId) || '未指定' }}</dd></div>
        <div><dt>首次回應期限</dt><dd v-if="record.firstReplyDue" :class="{ late: Date.parse(record.firstReplyDue) < now }">
          {{ moment(record.firstReplyDue, now) }}（{{ countdown(record.firstReplyDue, now) }}）</dd><dd v-else>已回覆</dd></div>
        <div><dt>處理期限</dt><dd v-if="record.resolutionDue" :class="{ late: Date.parse(record.resolutionDue) < now }">
          {{ moment(record.resolutionDue, now) }}（{{ countdown(record.resolutionDue, now) }}）</dd><dd v-else>已解決</dd></div>
      </dl>
      <p v-if="data.incomplete" role="alert">部分調查或異常資料暫時無法讀取，請重新載入。</p>
      <div v-if="data.graph" class="investigation" :class="{ routed:data.graph.revision }">
        <FaultPanel :graph="data.graph" :engineer="!!engineer" :evidence="data.run?.evidence" />
        <PagePanel v-if="data.graph.revision" :path="path" :run="data.graph.runId" :revision="data.graph.revision" :number="record.number" :incidents="data.linked" />
      </div>
      <div class="tabs">
        <button :aria-pressed="tab === 'case'" @click="tab = 'case'">案件與歷程</button>
        <button :aria-pressed="tab === 'work'" @click="tab = 'work'">{{ engineer ? '處理、回覆與證據' : '處理與回覆' }}</button>
      </div>
      <div class="columns" @focusin="editing = true" @focusout="editing = false">
        <div :class="{ hidden: tab !== 'case' }">
          <section>
            <small>下一步</small>
            <h2>{{ detail.nextStep }}</h2>
            <p v-if="data.run && data.run.nextStep !== detail.nextStep">{{ data.run.nextStep }}</p>
            <div v-if="stalled" class="bar" role="group" aria-label="分析未完成的後續處理">
              <ElButton v-if="engineer && data.run?.evidence?.length" @click="goTo('timeline')">查看事件時間線</ElButton>
              <ElButton v-if="canInvestigate && !running" @click="goTo('supplement')">補充線索重新調查</ElButton>
              <ElButton v-if="active && canReply" @click="goTo('reply')">前往客服回覆</ElButton>
            </div>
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
            </details>
          </section>
          <section aria-labelledby="attachments">
            <h2 id="attachments">附件</h2>
            <AttachmentPanel :files="files" :writable="active && session.canWrite" @add="files.add($event, id)" />
          </section>
          <section v-if="data.run">
            <h2>調查進度 · 第 {{ data.run.run.revision }} 版</h2>
            <CoverageView :coverage="data.run.coverage" :technical="!!engineer" />
            <ol v-if="data.run.candidates.length" aria-label="調查候選">
              <li v-for="item in data.run.candidates" :key="item.id">
                {{ format(item.at) }} · 相差 {{ item.offsetSeconds }} 秒
                {{ item.basis?.join('、') }}
                <strong v-if="item.id === data.run.selectedId">已確認</strong>
              </li>
            </ol>
            <form v-if="canInvestigate && !running && gaps.length" @submit.prevent="retrySource">
              <fieldset :disabled="busy">
                <label>缺漏來源
                  <select v-model="retry.sourceId" required @change="retry.runId = record?.runId || ''">
                    <option value="">選擇重試來源</option>
                    <option v-for="source in gaps" :key="source" :value="source">{{ source }}</option>
                  </select>
                </label>
                <label>重試原因<textarea v-model.trim="retry.reason" required /></label>
                <ElButton native-type="submit" :disabled="busy || !retry.sourceId || !retry.reason">重試指定來源</ElButton>
              </fieldset>
            </form>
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
              <ElButton v-if="item.suggestedReply && canReply && active" :disabled="busy || !!reply.body.trim()"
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
          <section v-if="engineer && data.run?.gaps?.length">
            <h2>調查缺口</h2>
            <ul><li v-for="gap in data.run.gaps" :key="gap">{{ gap }}</li></ul>
          </section>
          <EvidenceView v-if="engineer && data.run?.evidence?.length" :key="data.run.run.id"
            :evidence="data.run.evidence" :coverage="data.run.coverage" :analysis="data.run.analysis" />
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
          <section v-if="canPropose || proposed">
            <h2 id="proposal">案例知識</h2>
            <p v-if="proposed">案例已送出審核。<RouterLink :to="{ path: '/knowledge', query: { id: proposed } }">查看提案</RouterLink></p>
            <ProposalForm v-if="canPropose && proposal.open" v-model="proposal" :busy="busy" @submit="propose" @cancel="proposal = emptyProposal()" />
            <template v-else-if="canPropose">
              <p>把已確認的原因與解法分享給其他團隊，審核後才能搜尋。</p>
              <ElButton @click="proposal.open = true">提出案例</ElButton>
            </template>
          </section>
          <section v-if="active && canReply">
            <h2 id="reply" tabindex="-1">客服回覆</h2>
            <template v-if="assessment?.suggestedReply">
              <p>建議回覆草稿，尚未送出　{{ assessment.suggestedReply }}</p>
              <ElButton :disabled="busy || !!reply.body.trim()"
                @click="useSuggestion(assessment.suggestedReply)">帶入建議回覆</ElButton>
              <p v-if="reply.body.trim()">已有回覆內容，清空後才能帶入建議。</p>
            </template>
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
          <section v-if="canInvestigate">
            <h2 id="supplement" tabindex="-1">補件與確認候選</h2>
            <p v-if="data.run">目前調查 · 第 {{ data.run.run.revision }} 版</p>
            <form @submit.prevent="investigate">
              <fieldset :disabled="busy || running">
                <label v-if="current === 'awaiting_candidate' && data.run?.candidates.length">候選操作
                  <select v-model="supplement.candidateId" @change="supplement.previousRunId = record?.runId || ''">
                    <option value="">僅補件</option>
                    <option v-for="(item, index) in data.run.candidates" :key="item.id" :value="item.id">
                      候選 {{ index + 1 }} ·
                      {{ format(item.at) }} · 相差 {{ item.offsetSeconds }} 秒 · {{ item.basis?.join('、') }}
                    </option>
                  </select>
                </label>
                <p v-if="supplement.candidateId">只確認所選候選，不會送出其他線索。</p>
                <div v-else class="clues">
                  <label v-for="(name, key) in fields" :key="key">{{ name }}
                    <input v-model.trim="supplement.clues[key]" :type="key === 'occurredAt' ? 'datetime-local' : 'text'"
                      :pattern="key === 'tracePrefix' ? prefixPattern : undefined" />
                  </label>
                </div>
                <label>{{ supplement.candidateId ? '確認原因' : '補件原因' }}<textarea v-model.trim="supplement.reason" required /></label>
                <ElButton type="primary" native-type="submit" :disabled="busy || !supplement.reason">{{ supplement.candidateId ? '確認候選' : '送出調查' }}</ElButton>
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
.bar a { text-decoration:none; font-weight:550; }
.case-meta,.facts { display:flex; align-items:center; gap:10px; flex-wrap:wrap; font-size:14px; }
.case-meta span,dt { color:var(--muted); }
.case-meta b { padding:2px 9px; border-radius:5px; background:var(--tint); color:var(--accent); }
.case-meta .critical { color:var(--danger); background:color-mix(in srgb,var(--danger) 9%,var(--panel)); }
.facts { gap:12px 32px; margin:0 0 20px; }
.facts div { display:flex; flex-wrap:wrap; gap:8px; }
dd { margin:0; }
.late { color:var(--danger); font-weight:600; }
h1 { margin:10px 0 12px; }
.investigation { display:grid; gap:16px; margin-bottom:16px; align-items:start; grid-template-columns:minmax(0,1fr); }
@media(min-width:1140px){.routed { grid-template-columns:minmax(0,1fr) minmax(312px,29%); }}
.tabs { display: none; }
.clues { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(160px, 100%), 1fr)); gap: 0 12px; }
.clues label { margin: 6px 0; min-width: 0; }
article { white-space: pre-line; padding-block: 12px; border-top: 1px solid var(--line); }
time { color: var(--muted); font-size: .9rem; }
summary { cursor: pointer; color: var(--accent); }
@media (max-width: 960px) {
  .hidden { display: none; }
  .tabs { display: flex; margin-bottom: 12px; }
  .tabs button { flex: 1; font: inherit; padding: 10px; border: 0; color: inherit; background: var(--panel); }
  .tabs button[aria-pressed=true] { color: var(--accent); border-bottom: 3px solid; }
}
</style>
