<script setup lang="ts">
import { computed, nextTick, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ElButton } from 'element-plus'
import { countdown, exact, moment, useNow } from './clock'
import { useDirectory } from './directory'
import { useSession } from './session'
import { actions, fields, progress, providerStates, repairs, statuses } from './detail'
import UiIcon from './UiIcon.vue'
import FaultPanel from './FaultPanel.vue'
import PagePanel from './PagePanel.vue'
import EvidenceView from './EvidenceView.vue'
import CoverageView from './CoverageView.vue'
import AttachmentPanel from './AttachmentPanel.vue'
import ProposalForm from './ProposalForm.vue'
import ActionForm from './case/ActionForm.vue'
import InvestigationHistory from './case/InvestigationHistory.vue'
import RepairPanel from './case/RepairPanel.vue'
import ReplyForm from './case/ReplyForm.vue'
import RetryForm from './case/RetryForm.vue'
import AskCaller from './case/AskCaller.vue'
import SupplementForm from './case/SupplementForm.vue'
import { useCaseAction } from './case/useCaseAction'
import { useCaseFile } from './case/useCaseFile'
import { useReply } from './case/useReply'
import { useRetry } from './case/useRetry'
import { useSupplement } from './case/useSupplement'
import { audiences, emptyProposal, type Article } from './knowledge'
import { useAttachments } from './useAttachments'
import { useUnsaved } from './useUnsaved'

const route = useRoute()
const session = useSession()
const directory = useDirectory()
const now = useNow()
void directory.refresh()
const id = computed(() => String(route.params.id))
const file = useCaseFile(() => id.value)
const { data, busy, error, notice, savedMessage, reload, refresh, save, path, record, active, engineer, running,
  canReply, canInvestigate, canPropose, progress: current } = file
// Each form keeps its input here, because the page below goes away while the case cannot be read.
const action = useCaseAction(file)
const reply = useReply(file)
const retry = useRetry(file)
const supplement = useSupplement(file)
const { available } = action
const { gaps, open: canRetry } = retry
const { open: replying } = reply
const files = useAttachments('caseId')
const proposal = ref(emptyProposal())
const proposed = shallowRef('')
const tab = shallowRef('case')
file.onReset(() => {
  files.reset()
  proposal.value = emptyProposal()
  proposed.value = ''
  tab.value = 'case'
})

const detail = computed(() => data.value?.detail)
const assessment = computed(() => data.value?.run?.assessment ?? detail.value?.assessment)
const waitingForAI = computed(() => current.value === 'analyzing' && data.value?.run?.providerState === 'unknown')
const guidance = computed(() => {
  const value = data.value
  if (!value || value.incomplete || !replying.value || record.value?.status === 'resolved') return
  if (value.linked.length) {
    if (value.linked.every(i => i.status === 'fixed')) return '維運團隊已回報修復。請先核對原操作結果，若仍有異常，請提供發生時間與錯誤代碼，方便我們追查。'
    if (value.linked.some(i => i.status === 'investigating')) return '維運團隊正在查證相關異常。請先保留操作時間與錯誤訊息，目前尚無確定的恢復時間。'
    return '您的報案已與相關異常一併追蹤。我們會再核對這次操作是否成功，目前還無法確認已恢復。'
  }
  if (value.similar?.count) return '我們已記錄您的問題，正在核對是否與其他報案有關。請先保留畫面訊息，避免重複送出。'
  if (running.value) return '系統正在核對操作紀錄，請先保留畫面與操作時間。'
  if (current.value === 'waiting_clues' || current.value === 'insufficient') return '請問您大約幾點操作？畫面有顯示錯誤代碼或追蹤碼嗎？請勿提供密碼或驗證碼。'
})
const suggestion = computed(() => assessment.value?.aiAssisted ? assessment.value.nextSteps[0] : undefined)
const contact = computed(() => {
  const path = data.value?.graph?.supportPath
  if (engineer.value || !path || path.length < 2) return ''
  const calls = path.slice(1).map((name, i) => path[i] + '呼叫' + name).join('，')
  const check = suggestion.value || '請協助查明原因並回報處理結果。'
  return `${record.value?.number}｜${calls}。${path.at(-1)}回傳錯誤，根因待查。${check}`
})
const stalled = computed(() => !waitingForAI.value && ['unknown', 'failed', 'cancelled'].includes(data.value?.run?.providerState ?? ''))
const eventNames: Record<string, string> = {
  ...actions, reply: '實際回覆', received: '受理', supplement: '補件',
  select_candidate: '確認候選', retry_sources: '重試缺漏來源',
  repair_check: '修復重測', analysis_feedback: '研判回饋',
}

const editing = shallowRef(false)
const copiedNumber = shallowRef(false)
let copyTimer: number | undefined
const editableSelector = 'input, textarea, select'
function onColumnsFocusIn(event: FocusEvent) {
  if (event.target instanceof Element && event.target.matches(editableSelector)) editing.value = true
}
function onColumnsFocusOut(event: FocusEvent) {
  const next = event.relatedTarget
  if (!(next instanceof Element) || !next.matches(editableSelector) || !(event.currentTarget as Element | null)?.contains(next)) {
    editing.value = false
  }
}
async function copyNumber() {
  if (!record.value) return
  try {
    await navigator.clipboard.writeText(record.value.number)
    copiedNumber.value = true
    window.clearTimeout(copyTimer)
    copyTimer = window.setTimeout(() => { copiedNumber.value = false }, 2000)
  } catch { /* Clipboard may be blocked in restricted contexts. */ }
}
onScopeDispose(() => window.clearTimeout(copyTimer))
watch(data, (value, old) => {
  // Pending uploads survive a reload of the case.
  if (value) files.merge(value.detail.attachments)
  if (value?.detail.record.version !== old?.detail.record.version) editing.value = false
})

const hasDraft = computed(() => [action, reply, supplement, retry].some(form => form.dirty.value))
useUnsaved(() => hasDraft.value)

const hidden = shallowRef(document.hidden)
const visibility = () => { hidden.value = document.hidden }
document.addEventListener('visibilitychange', visibility)
onScopeDispose(() => document.removeEventListener('visibilitychange', visibility))
watch([data, busy, hasDraft, editing, hidden], (_, __, cleanup) => {
  if (!hidden.value && !editing.value && !busy.value && !hasDraft.value && !error.value && (running.value || data.value?.linked.some(i => i.status !== 'fixed'))) {
    const timer = window.setTimeout(refresh, running.value ? 5000 : 30000)
    cleanup(() => window.clearTimeout(timer))
  }
}, { immediate: true })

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
  reply.suggest(body)
}

async function goTo(target: string) {
  tab.value = 'work'
  await nextTick()
  const heading = document.getElementById(target)
  heading?.scrollIntoView({ block: 'start' })
  heading?.focus({ preventScroll: true })
}
</script>

<template>
  <div class="detail">
    <div class="bar">
      <RouterLink to="/"><UiIcon name="back" /> 返回工作台</RouterLink>
      <ElButton :aria-disabled="busy" @click="reload()">重新載入</ElButton>
    </div>
    <p v-if="notice" class="flash" :class="{ success: notice === savedMessage }" role="status">{{ notice }}</p>
    <p v-if="error" class="flash" role="alert">{{ error }}</p>
    <p v-if="busy && !data" role="status">正在讀取案件…</p>
    <template v-if="data && detail && record && current">
      <div class="case-meta">
        <strong>{{ record.number }}</strong>
        <button type="button" class="copy-id" :aria-label="'複製案號 ' + record.number" @click="copyNumber">{{ copiedNumber ? '已複製' : '複製案號' }}</button>
        <b :class="{ critical:record.priority==='P1' }">{{ record.priority }}</b>
        <b>{{ statuses[record.status] }}</b>
        <span>自動調查　{{ current === 'completed' && stalled ? '調查結束' : progress[current] }}</span>
        <span v-if="data.run?.providerState">AI 分析　{{ waitingForAI ? '等待回應' : providerStates[data.run.providerState] }}</span>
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
      <aside v-if="data.similar?.count" aria-label="相似報案">
        <strong>近 15 分鐘另有 {{ data.similar.count }} 件相似報案</strong>
        <p>同一系統、相同錯誤碼，僅統計可見且尚未解決的案件。請核對是否為同一故障。</p>
      </aside>
      <aside v-for="impact in data.similar?.impacts" :key="impact.id" aria-label="共同故障範圍">
        <strong>{{ impact.linked ? '已關聯異常' : '相似案件涉及的異常，待工程確認' }} · </strong>
        <RouterLink :to="{ path: '/incidents', query: { id: impact.id, caseId: record.id } }">{{ impact.title }}</RouterLink>
        <p>可見關聯共 {{ impact.cases }} 件，涉及 {{ impact.systems }} 個已登記系統。{{ impact.linked ? '請追蹤共同處理進度。' : '本案尚未計入，請勿直接判定根因。' }}</p>
      </aside>
      <InvestigationHistory v-if="data.run" :run="data.run" :received-at="record.receivedAt"
        :running="running && !stalled" :waiting="waitingForAI" :paused="editing || hasDraft"
        :failed-refresh="!!error" :show-next="data.run.nextStep !== detail.nextStep" />
      <div v-if="data.graph" class="investigation" :class="{ routed:data.graph.revision }">
        <FaultPanel :contact="contact" :suggestion="suggestion" :graph="data.graph" :engineer="engineer" :evidence="data.run?.evidence" />
        <PagePanel v-if="data.graph.revision" :case-version="record.version" :contact="contact" :path="path" :run="data.graph.runId" :revision="data.graph.revision" :number="record.number" :incidents="data.linked" />
      </div>
      <AskCaller v-if="canInvestigate && canReply && !running && current !== 'awaiting_candidate'"
        :waiting="current === 'waiting_clues' || current === 'insufficient'" :clues="detail.intake?.clues"
        :questions="assessment?.questions" :draft="supplement.draft" :busy="busy" @submit="supplement.submit" />
      <aside v-if="guidance" aria-label="客服即時應對">
        <strong>系統建議話術 · 請先核對再回覆</strong>
        <p>{{ guidance }}</p>
        <ElButton :disabled="busy || !!reply.draft.body.trim()" @click="useSuggestion(guidance)">帶入應對話術</ElButton>
      </aside>
      <RepairPanel v-if="data.run" :file="file" />
      <div class="tabs">
        <button :aria-pressed="tab === 'case'" @click="tab = 'case'">案件與歷程</button>
        <button :aria-pressed="tab === 'work'" @click="tab = 'work'">{{ engineer ? '處理、回覆與證據' : '處理與回覆' }}</button>
      </div>
      <div class="columns" @focusin="onColumnsFocusIn" @focusout="onColumnsFocusOut">
        <div :class="{ hidden: tab !== 'case' }">
          <section>
            <small>下一步</small>
            <h2>{{ detail.nextStep }}</h2>
            <div v-if="stalled" class="bar" role="group" aria-label="分析未完成的後續處理">
              <ElButton v-if="engineer && data.run?.evidence?.length" @click="goTo('timeline')">查看事件時間線</ElButton>
              <ElButton v-if="canInvestigate && !running" @click="goTo('supplement')">補充線索重新調查</ElButton>
              <ElButton v-if="active && canReply" @click="goTo('reply')">前往客服回覆</ElButton>
            </div>
            <p v-for="q in canInvestigate && canReply && !running && current !== 'awaiting_candidate' ? [] : assessment?.questions" :key="q">待補問　{{ q }}</p>
            <template v-if="assessment">
              <h2>{{ assessment.preliminary ? '初步研判' : '研判摘要' }}</h2>
              <p>{{ assessment.summary }}</p>
              <p v-if="assessment.possibleSystem">可能異常系統　{{ assessment.possibleSystem }}</p>
              <ul><li v-for="step in assessment.nextSteps" :key="step">{{ step }}</li></ul>
            </template>
            <details>
              <summary>受理資料 · {{ exact(record.receivedAt) }}</summary>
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
            <CoverageView :coverage="data.run.coverage" :technical="engineer" />
            <ol v-if="data.run.candidates.length" aria-label="調查候選">
              <li v-for="item in data.run.candidates" :key="item.id">
                {{ exact(item.at) }} · 相差 {{ item.offsetSeconds }} 秒
                {{ item.basis?.join('、') }}
                <strong v-if="item.id === data.run.selectedId">已確認</strong>
              </li>
            </ol>
            <RetryForm v-if="canRetry" v-model="retry.draft" :busy="busy" :gaps="gaps" :run-id="record.runId" @submit="retry.submit" />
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
              <ElButton v-if="item.suggestedReply && canReply && active" :disabled="busy || !!reply.draft.body.trim()"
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
              <time>{{ exact(event.at) }} · {{ event.actorId || '系統' }}</time>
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
          <ActionForm v-if="available.length || action.draft.action" v-model="action.draft" :available="available" :busy="busy" @submit="action.submit" />
          <section v-if="canPropose || proposed">
            <h2 id="proposal">案例知識</h2>
            <p v-if="proposed">案例已送出審核。<RouterLink :to="{ path: '/knowledge', query: { id: proposed } }">查看提案</RouterLink></p>
            <ProposalForm v-if="canPropose && proposal.open" v-model="proposal" :busy="busy" @submit="propose" @cancel="proposal = emptyProposal()" />
            <template v-else-if="canPropose">
              <p>把已確認的原因與解法分享給其他團隊，審核後才能搜尋。</p>
              <ElButton @click="proposal.open = true">提出案例</ElButton>
            </template>
          </section>
          <ReplyForm v-if="replying" v-model="reply.draft" :busy="busy" :suggestion="assessment?.suggestedReply"
            @submit="reply.submit" @suggest="useSuggestion(assessment?.suggestedReply)" />
          <SupplementForm v-if="canInvestigate" v-model="supplement.draft" :busy="busy" :running="running" :run="data.run"
            :run-id="record.runId" :choosing="current === 'awaiting_candidate'" @submit="supplement.submit" />
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
.bar a { display:inline-flex; gap:6px; align-items:center; min-height:40px; text-decoration:none; font-weight:550; }
.case-meta,.facts { display:flex; align-items:center; gap:10px; flex-wrap:wrap; font-size:14px; }
.case-meta span,dt { color:var(--muted); }
.case-meta b { padding:2px 9px; border-radius:5px; background:var(--tint); color:var(--accent); }
.case-meta .copy-id { padding:2px 8px; border:1px solid var(--line); border-radius:6px; background:var(--panel); color:var(--accent); font:inherit; font-size:13px; cursor:pointer; }
.case-meta .copy-id:hover { border-color:var(--accent); background:var(--tint); }
.case-meta .critical { color:var(--danger); background:color-mix(in srgb,var(--danger) 9%,var(--panel)); }
.facts { gap:12px 32px; margin:0 0 20px; }
.facts div { display:flex; flex-wrap:wrap; gap:8px; }
dd { margin:0; }
.late { color:var(--danger); font-weight:600; }
h1 { margin:10px 0 12px; }
.investigation { display:grid; gap:16px; margin-bottom:16px; align-items:start; grid-template-columns:minmax(0,1fr); }
@media(min-width:1140px){.routed { grid-template-columns:minmax(0,1fr) minmax(312px,29%); }}
.tabs { display: none; }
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
