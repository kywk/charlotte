<script setup lang="ts">
import { computed, nextTick, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ElButton } from 'element-plus'
import { countdown, exact, moment, useNow } from './clock'
import { useDirectory } from './directory'
import { useSession } from './session'
import { actions, fields, progress, providerStates, repairs, statuses } from './detail'
import { mergeLabels, said, saidAll, useI18n } from './i18n'
import TabList from './TabList.vue'
import TabPanel from './TabPanel.vue'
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
const { t } = useI18n()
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
const tab = shallowRef('overview')
file.onReset(() => {
  files.reset()
  proposal.value = emptyProposal()
  proposed.value = ''
  tab.value = 'overview'
})

const detail = computed(() => data.value?.detail)
const assessment = computed(() => data.value?.run?.assessment ?? detail.value?.assessment)
const waitingForAI = computed(() => current.value === 'analyzing' && data.value?.run?.providerState === 'unknown')
const guidance = computed(() => {
  const value = data.value
  if (!value || value.incomplete || !replying.value || record.value?.status === 'resolved') return
  if (value.linked.length) {
    if (value.linked.every(i => i.status === 'fixed')) return t('guide.fixed')
    if (value.linked.some(i => i.status === 'investigating')) return t('guide.investigating')
    return t('guide.linked')
  }
  if (value.similar?.count) return t('guide.similar')
  if (running.value) return t('guide.running')
  if (current.value === 'waiting_clues' || current.value === 'insufficient') return t('guide.clues')
})
const suggestion = computed(() => assessment.value?.aiAssisted ? saidAll(assessment.value.nextSteps, assessment.value.nextStepCodes)[0] : undefined)
const suggestedReply = computed(() => assessment.value?.suggestedReply && said(assessment.value.suggestedReply, assessment.value.suggestedReplyCode))
const contact = computed(() => {
  const path = data.value?.graph?.supportPath
  if (engineer.value || !path || path.length < 2) return ''
  const calls = path.slice(1).map((name, i) => t('contact.call', { from: path[i], to: name })).join(t('contact.callSeparator'))
  const check = suggestion.value || t('contact.ask')
  return t('contact.text', { number: record.value?.number, calls, last: path.at(-1), check })
})
const stalled = computed(() => !waitingForAI.value && ['unknown', 'failed', 'cancelled'].includes(data.value?.run?.providerState ?? ''))
const eventNames: Record<string, string> = mergeLabels(actions, {
  get reply() { return t('event.reply') }, get received() { return t('event.received') }, get supplement() { return t('event.supplement') },
  get select_candidate() { return t('event.select_candidate') }, get retry_sources() { return t('event.retry_sources') },
  get repair_check() { return t('event.repair_check') }, get analysis_feedback() { return t('event.analysis_feedback') },
})

const editing = shallowRef(false)
const copiedNumber = shallowRef(false)
let copyTimer: number | undefined
const editableSelector = 'input, textarea, select'
function onFormFocusIn(event: FocusEvent) {
  if (event.target instanceof Element && event.target.matches(editableSelector)) editing.value = true
}
function onFormFocusOut(event: FocusEvent) {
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

const hasEvidence = computed(() => !!data.value?.run || canInvestigate.value)
const hasWork = computed(() => !!(available.value.length || action.draft.action || canPropose.value || proposed.value
  || replying.value || data.value?.run?.repair))
const tabs = computed(() => [
  { key: 'overview', label: t('case.tab.overview') },
  ...hasEvidence.value ? [{ key: 'evidence', label: t('case.tab.evidence') }] : [],
  ...hasWork.value ? [{ key: 'work', label: t('case.tab.work') }] : [],
  { key: 'records', label: t('case.tab.records') },
])
// A saved change can close the last form of the open tab.
watch(tabs, items => {
  if (data.value && !items.some(item => item.key === tab.value)) tab.value = 'overview'
})

const places = { timeline: 'evidence', supplement: 'evidence', reply: 'work' }
function useSuggestion(body?: string) {
  reply.suggest(body)
  void goTo('reply')
}

async function goTo(target: keyof typeof places) {
  tab.value = places[target]
  await nextTick()
  const heading = document.getElementById(target)
  heading?.scrollIntoView({ block: 'start' })
  heading?.focus({ preventScroll: true })
}
</script>

<template>
  <div class="detail">
    <div class="bar">
      <RouterLink to="/"><UiIcon name="back" width="16" height="16" /> {{ t('case.back') }}</RouterLink>
      <ElButton :aria-disabled="busy" @click="reload()">{{ t('app.reload') }}</ElButton>
    </div>
    <p v-if="notice" class="flash" :class="{ success: notice === savedMessage }" role="status">{{ notice }}</p>
    <p v-if="error" class="flash" role="alert">{{ error }}</p>
    <p v-if="busy && !data" role="status">{{ t('case.loading') }}</p>
    <template v-if="data && detail && record && current">
      <div class="case-meta">
        <strong>{{ record.number }}</strong>
        <button type="button" class="copy-id" :aria-label="t('case.copyNamed', { number: record.number })" @click="copyNumber">{{ copiedNumber ? t('case.copied') : t('case.copy') }}</button>
        <span class="ds-status" :data-tone="record.priority === 'P1' ? 'danger' : undefined">{{ record.priority }}</span>
        <span class="ds-status" data-tone="accent">{{ statuses[record.status] }}</span>
        <span>{{ t('case.progress', { state: current === 'completed' && stalled ? t('history.ended') : progress[current] }) }}</span>
        <span v-if="data.run?.providerState">{{ t('case.ai', { state: waitingForAI ? t('history.waiting') : providerStates[data.run.providerState] }) }}</span>
      </div>
      <div class="ds-head"><h1 class="ds-title">{{ said(record.summary, record.summaryCode) }}</h1></div>
      <p v-if="data.incomplete" role="alert">{{ t('case.incomplete') }}</p>
      <div class="ds-detail">
        <div @focusin="onFormFocusIn" @focusout="onFormFocusOut">
          <section class="ds-panel notices">
            <div>
              <small>{{ t('case.next') }}</small>
              <h2>{{ said(detail.nextStep, detail.nextStepCode) }}</h2>
              <ElButton v-if="canInvestigate && current === 'awaiting_candidate'" @click="goTo('supplement')">{{ t('case.toCandidates') }}</ElButton>
              <div v-if="stalled" class="bar" role="group" :aria-label="t('case.fallback')">
                <ElButton v-if="engineer && data.run?.evidence?.length" @click="goTo('timeline')">{{ t('case.toTimeline') }}</ElButton>
                <ElButton v-if="canInvestigate && !running" @click="goTo('supplement')">{{ t('case.toClues') }}</ElButton>
                <ElButton v-if="active && canReply" @click="goTo('reply')">{{ t('case.toReply') }}</ElButton>
              </div>
            </div>
            <div v-if="engineer && data.run?.gaps?.length">
              <strong>{{ t('case.gaps') }}</strong>
              <ul><li v-for="gap in saidAll(data.run.gaps, data.run.gapCodes)" :key="gap">{{ gap }}</li></ul>
            </div>
            <aside v-if="data.similar?.count" :aria-label="t('case.similar')">
              <strong>{{ t('case.similarCount', { count: data.similar.count }) }}</strong>
              <p>{{ t('case.similarNote') }}</p>
            </aside>
            <aside v-for="impact in data.similar?.impacts" :key="impact.id" :aria-label="t('case.shared')">
              <strong>{{ impact.linked ? t('case.linked') : t('case.suggested') }} · </strong>
              <RouterLink :to="{ path: '/incidents', query: { id: impact.id, caseId: record.id } }">{{ impact.title }}</RouterLink>
              <p>{{ t('case.impact', { cases: t('case.impactCases', { count: impact.cases }), systems: t('case.impactSystems', { count: impact.systems }), note: impact.linked ? t('case.impactLinked') : t('case.impactOpen') }) }}</p>
            </aside>
          </section>
          <TabList id="case" v-model="tab" :label="t('case.tabs')" :tabs="tabs" />
          <TabPanel id="case" v-model="tab" name="overview">
            <InvestigationHistory v-if="data.run" :run="data.run" :received-at="record.receivedAt"
              :running="running && !stalled" :waiting="waitingForAI" :paused="editing || hasDraft"
              :failed-refresh="!!error" :show-next="said(data.run.nextStep, data.run.nextStepCode) !== said(detail.nextStep, detail.nextStepCode)" />
            <FaultPanel v-if="data.graph" :contact="contact" :suggestion="suggestion" :graph="data.graph" :engineer="engineer" :evidence="data.run?.evidence" />
            <AskCaller v-if="canInvestigate && canReply && !running && current !== 'awaiting_candidate'"
              :waiting="current === 'waiting_clues' || current === 'insufficient'" :clues="detail.intake?.clues"
              :questions="assessment?.questions" :draft="supplement.draft" :busy="busy" @submit="supplement.submit" />
            <aside v-if="guidance" class="ds-panel" :aria-label="t('case.guide')">
              <strong>{{ t('case.guideNote') }}</strong>
              <p>{{ guidance }}</p>
              <ElButton :disabled="busy || !!reply.draft.body.trim()" @click="useSuggestion(guidance)">{{ t('case.guideUse') }}</ElButton>
            </aside>
            <section class="ds-panel">
              <p v-for="q in canInvestigate && canReply && !running && current !== 'awaiting_candidate' ? [] : assessment?.questions" :key="q">{{ t('ask.question', { q }) }}</p>
              <template v-if="assessment">
                <h2>{{ assessment.preliminary ? t('case.preliminary') : t('case.assessment') }}</h2>
                <p>{{ said(assessment.summary, assessment.summaryCode, assessment.summaryParams) }}</p>
                <p v-if="assessment.possibleSystem">{{ t('case.possibleSystem', { system: assessment.possibleSystem }) }}</p>
                <ul><li v-for="step in saidAll(assessment.nextSteps, assessment.nextStepCodes)" :key="step">{{ step }}</li></ul>
              </template>
              <details>
                <summary>{{ t('case.intake', { at: exact(record.receivedAt) }) }}</summary>
                <p>{{ detail.intake?.description }}</p>
                <p v-if="detail.intake?.contact">{{ t('case.contact', { contact: detail.intake.contact }) }}</p>
                <p v-for="(value, key) in detail.intake?.clues" :key="key">{{ fields[key] }}　{{ value }}</p>
                <p v-if="detail.intake?.externalRef">{{ t('case.external', { number: detail.intake.externalRef }) }}</p>
              </details>
            </section>
            <section class="ds-panel">
              <h2>{{ t('nav.incidents') }}</h2>
              <RouterLink v-if="engineer" :to="{ path: '/incidents', query: { caseId: record.id } }">
                {{ t('case.chooseIncident') }}
              </RouterLink>
              <article v-for="item in data.linked" :key="item.id">
                <RouterLink :to="{ path: '/incidents', query: { id: item.id } }">{{ item.title }}</RouterLink> · {{ repairs[item.status] }}
                <p>{{ item.cause }} {{ item.progress }}</p>
                <p v-if="item.suggestedReply">{{ t('case.suggestedReply', { text: item.suggestedReply }) }}</p>
                <ElButton v-if="item.suggestedReply && canReply && active" :disabled="busy || !!reply.draft.body.trim()"
                  @click="useSuggestion(item.suggestedReply)">{{ t('case.useIncidentReply') }}</ElButton>
              </article>
              <p v-if="!data.linked.length && !data.suggestions?.length && !data.incomplete">{{ t('case.noIncident') }}</p>
              <p v-for="item in data.suggestions" :key="item.id">{{ t('case.maybeRelated') }}
                <RouterLink :to="{ path: '/incidents', query: { id: item.id, caseId: record.id } }">{{ item.title }}</RouterLink>
                {{ t('case.toConfirm') }}
              </p>
            </section>
          </TabPanel>
          <TabPanel v-if="hasEvidence" id="case" v-model="tab" name="evidence">
            <section v-if="data.run" class="ds-panel">
              <h2>{{ t('case.run', { n: data.run.run.revision }) }}</h2>
              <CoverageView :coverage="data.run.coverage" :technical="engineer" />
              <ol v-if="data.run.candidates.length" :aria-label="t('case.candidates')">
                <li v-for="item in data.run.candidates" :key="item.id">
                  {{ t('case.candidate', { at: exact(item.at), seconds: item.offsetSeconds, basis: saidAll(item.basis, item.basisCodes).join(t('list.separator')) }) }}
                  <strong v-if="item.id === data.run.selectedId">{{ t('case.confirmed') }}</strong>
                </li>
              </ol>
              <RetryForm v-if="canRetry" v-model="retry.draft" :busy="busy" :gaps="gaps" :run-id="record.runId" @submit="retry.submit" />
            </section>
            <EvidenceView v-if="engineer && data.run?.evidence?.length" :key="data.run.run.id"
              :evidence="data.run.evidence" :coverage="data.run.coverage" :analysis="data.run.analysis" />
            <SupplementForm v-if="canInvestigate" v-model="supplement.draft" :busy="busy" :running="running" :run="data.run"
              :run-id="record.runId" :choosing="current === 'awaiting_candidate'" @submit="supplement.submit" />
          </TabPanel>
          <TabPanel v-if="hasWork" id="case" v-model="tab" name="work">
            <RepairPanel v-if="data.run" :file="file" />
            <ActionForm v-if="available.length || action.draft.action" v-model="action.draft" :available="available" :busy="busy" @submit="action.submit" />
            <section v-if="canPropose || proposed" class="ds-panel">
              <h2 id="proposal">{{ t('case.article') }}</h2>
              <p v-if="proposed">{{ t('case.articleSent') }}<RouterLink :to="{ path: '/knowledge', query: { id: proposed } }">{{ t('case.articleView') }}</RouterLink></p>
              <ProposalForm v-if="canPropose && proposal.open" v-model="proposal" :busy="busy" @submit="propose" @cancel="proposal = emptyProposal()" />
              <template v-else-if="canPropose">
                <p>{{ t('case.articleHint') }}</p>
                <ElButton @click="proposal.open = true">{{ t('case.propose') }}</ElButton>
              </template>
            </section>
            <ReplyForm v-if="replying" v-model="reply.draft" :busy="busy" :suggestion="suggestedReply"
              @submit="reply.submit" @suggest="useSuggestion(suggestedReply)" />
          </TabPanel>
          <TabPanel id="case" v-model="tab" name="records">
            <section class="ds-panel" aria-labelledby="attachments">
              <h2 id="attachments">{{ t('case.attachments') }}</h2>
              <AttachmentPanel :files="files" :writable="active && session.canWrite" @add="files.add($event, id)" />
            </section>
            <section class="ds-panel">
              <h2>{{ t('case.history') }}</h2>
              <p v-if="!detail.events.length">{{ t('case.noHistory') }}</p>
              <article v-for="(event, i) in detail.events" :key="i">
                <time>{{ exact(event.at) }} · {{ event.actorId || t('common.system') }}</time>
                <div><b>{{ eventNames[event.action] || event.action }}</b>
                  {{ event.from && statuses[event.from] }} {{ event.to && '→ ' + statuses[event.to] }}</div>
                <div>{{ event.reason && said(event.reason, event.reasonCode) }}</div><div>{{ event.note && said(event.note, event.noteCode, event.noteParams) }}</div>
              </article>
            </section>
          </TabPanel>
        </div>
        <aside class="case-aside" :aria-label="t('case.info')">
          <section class="ds-panel case-facts">
            <div class="ds-panel-head"><h2>{{ t('case.info') }}</h2></div>
            <dl class="ds-facts">
              <dt>{{ t('common.assignee') }}</dt><dd>{{ record.ownerId || t('cases.view.unclaimed') }}</dd>
              <dt>{{ t('common.team') }}</dt><dd>{{ directory.team(record.teamId) || t('cases.unassigned') }}</dd>
              <dt>{{ t('common.system') }}</dt><dd>{{ directory.system(record.systemId) || t('case.unspecified') }}</dd>
              <dt>{{ t('case.firstDue') }}</dt><dd v-if="record.firstReplyDue" :class="{ late: Date.parse(record.firstReplyDue) < now }">
                {{ t('case.dueAt', { at: moment(record.firstReplyDue, now), left: countdown(record.firstReplyDue, now) }) }}</dd><dd v-else>{{ t('case.replied') }}</dd>
              <dt>{{ t('case.resolutionDue') }}</dt><dd v-if="record.resolutionDue" :class="{ late: Date.parse(record.resolutionDue) < now }">
                {{ t('case.dueAt', { at: moment(record.resolutionDue, now), left: countdown(record.resolutionDue, now) }) }}</dd><dd v-else>{{ t('status.resolved') }}</dd>
              <dt>{{ t('case.version') }}</dt><dd>{{ record.version }}</dd>
            </dl>
          </section>
          <PagePanel v-if="data.graph?.revision" :case-version="record.version" :contact="contact" :path="path" :run="data.graph.runId" :revision="data.graph.revision" :number="record.number" :incidents="data.linked" />
        </aside>
      </div>
    </template>
  </div>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
.bar a { display: inline-flex; gap: 6px; align-items: center; min-height: 36px; text-decoration: none; font-weight: 600; }
.case-meta { display: flex; align-items: center; gap: 6px 12px; flex-wrap: wrap; margin-bottom: 4px; }
.case-meta > span:not(.ds-status) { color: var(--muted); }
.copy-id { padding: 0; border: 0; background: none; color: var(--accent); font: inherit; }
.copy-id:hover { text-decoration: underline; text-underline-offset: 4px; }
.late { color: var(--danger); font-weight: 600; }
.notices { margin-bottom: 8px; }
.notices h2 { margin: 0; }
.notices .el-button, .notices .bar { margin: 12px 0 0; }
.notices .bar .el-button { margin: 0; }
.notices .bar { justify-content: flex-start; }
.notices > * + * { margin-top: 12px; padding-top: 12px; border-top: 1px solid var(--line); }
.notices :is(p, ul) { margin: 4px 0 0; color: var(--muted); }
article { white-space: pre-line; padding-block: 12px; border-top: 1px solid var(--line); }
time { color: var(--muted); font-size: 13px; }
summary { cursor: pointer; color: var(--accent); }
/* Deadlines and owner stay above the tabs once the two columns no longer fit. */
@media (max-width: 960px) {
  .case-aside { display: contents; }
  .case-aside > .ds-panel { margin: 0; }
  .case-facts { order: -1; }
}
</style>
