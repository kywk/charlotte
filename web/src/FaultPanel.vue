<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { ElButton } from 'element-plus'
import ContactBrief from './case/ContactBrief.vue'
import UiIcon from './UiIcon.vue'
import FaultSpace from './FaultSpace.vue'
import type { FaultGraph } from './fault'
import { saidAll, t } from './i18n'
import { grounds, told, type Evidence } from './detail'

const props = defineProps<{ contact?: string; suggestion?: string; graph: FaultGraph; evidence?: Evidence[]; engineer: boolean }>()
const selected = shallowRef('')
const list = shallowRef(false)
const spatial = shallowRef(false)
const expanded = shallowRef(false)
const roles: Record<string,string> = { get report() { return t('fault.role.report') }, get relay() { return t('fault.role.relay') }, get suspect() { return t('fault.role.suspect') }, get segment() { return t('fault.role.segment') },
  get rejected() { return t('fault.role.rejected') }, get success() { return t('fault.role.success') }, get excluded() { return t('fault.role.excluded') }, get unknown() { return t('fault.role.unknown') } }
const links: Record<string,string> = { get call() { return t('fault.link.call') }, get propagation() { return t('fault.link.propagation') }, get async() { return t('fault.link.async') }, get association() { return t('fault.link.association') } }
const nodes = computed(() => new Map(props.graph.nodes.map(n => [n.id,n])))
const focus = computed(() => nodes.value.get(selected.value) ?? nodes.value.get(props.graph.candidates[0]?.targetAttemptId ?? '') ?? props.graph.nodes[0])
const candidate = computed(() => props.graph.candidates.find(c => c.targetAttemptId === focus.value?.id))
const shown = computed(() => props.graph.nodes.filter(n => expanded.value || list.value || n.id === focus.value?.id || !['success','excluded','unknown'].includes(n.role)))
const connections = computed(() => props.graph.edges.filter(e => [e.from,e.to].includes(focus.value?.id ?? '')))
const proof = computed(() => props.evidence?.filter(e => focus.value?.evidenceIds?.includes(e.id) || candidate.value?.support?.includes(e.id) || candidate.value?.against?.includes(e.id)))
const title = (id: string) => nodes.value.get(id)?.service || t('fault.unknownService')
const primary = computed(() => {
  const [first, second] = props.graph.candidates
  return first && first.confidence !== second?.confidence ? nodes.value.get(first.targetAttemptId) : undefined
})
const labels = (id: string) => {
  const c = props.graph.candidates.find(item => item.targetAttemptId === id)
  return c ? (c.confidence === 'high' ? t('fault.high') : t('fault.medium')) : ''
}
watch(() => props.graph.runId, () => { selected.value = '' })
</script>

<template>
  <section class="ds-panel fault" :aria-label="t('fault.title')">
    <div class="ds-panel-head">
      <h2>{{ t('fault.title') }}</h2>
      <div v-if="engineer" class="ds-actions">
        <ElButton v-if="!list" :aria-pressed="expanded" @click="expanded = !expanded">{{ expanded ? t('fault.focus') : t('fault.expand') }}</ElButton>
        <div class="ds-switch">
          <button class="ds-option" :aria-pressed="!list && !spatial" @click="list = false; spatial = false">{{ t('fault.graph') }}</button>
          <button class="ds-option" :aria-pressed="spatial" @click="list = false; spatial = true">3D</button>
          <button class="ds-option" :aria-pressed="list" @click="list = true; spatial = false">{{ t('fault.list') }}</button>
        </div>
      </div>
    </div>
    <div v-if="primary" class="finding">
      <UiIcon name="alert" />
      <div><small>{{ t('fault.finding', { role: roles[primary.role], confidence: labels(primary.id) }) }}</small>
        <strong>{{ primary.service || t('fault.unknownService') }}</strong>
        <code v-if="engineer && primary.operationId">{{ primary.operationId }}</code>
      </div>
    </div>
    <p v-else-if="graph.candidates.length">{{ t('fault.tie') }}</p>
    <p v-else-if="!graph.gaps.length">{{ t('fault.none') }}</p>
    <ContactBrief v-if="!engineer && contact && graph.supportPath" :key="contact" :path="graph.supportPath" :text="contact" :suggestion="suggestion" />
    <div v-else-if="!engineer || list" class="calls">
      <component :is="engineer ? 'button' : 'div'" v-for="n in shown.filter(item => engineer || item.id !== primary?.id)" :key="n.id"
        :aria-pressed="engineer ? selected === n.id : undefined" @click="engineer && (selected = n.id)">
        <span>{{ n.service || t('fault.unknownService') }} · {{ roles[n.role] }} {{ labels(n.id) }}</span>
        <span v-if="n.attempt">{{ t('fault.attempt', { n: n.attempt }) }}</span>
        <code v-if="engineer">{{ n.operationId }}</code>
      </component>
    </div>
    <FaultSpace v-else-if="focus" :spatial="spatial" :roles="roles" :nodes="shown" :edges="graph.edges"
      :selected="focus.id" @select="selected = $event" />
    <aside v-if="engineer && focus" aria-live="polite">
      <div>
        <strong>{{ title(focus.id) }} · {{ roles[focus.role] }}</strong>
        <p>{{ focus.operationId || t('fault.unknownOperation') }}　{{ focus.statusCode }} {{ focus.errorCode }}</p>
        <p>{{ t('fault.period', { from: focus.startedAt, to: focus.endedAt, version: focus.version === 'unknown' ? t('fault.unknownVersion') : focus.version }) }}</p>
      </div>
      <div>
        <div v-for="(edge,i) in connections" :key="i" :class="edge.kind">
          {{ t('fault.edge', { from: title(edge.from), arrow: edge.kind === 'association' ? '—' : '→', to: title(edge.to), kind: links[edge.kind], basis: edge.basis }) }}
        </div>
        <details v-for="e in proof" :key="e.id">
          <summary>{{ candidate?.against?.includes(e.id) ? t('fault.against') : t('fault.cite') }} · {{ e.service }} {{ grounds(e) || e.at }}</summary>
          {{ told(e) }} {{ e.deployment?.commit }}
          <code v-if="e.location">{{ e.location.file }}:{{ e.location.line }} {{ e.location.symbol }} · {{ e.location.commit }}</code>
        </details>
      </div>
    </aside>
    <p v-for="gap in [...saidAll(graph.gaps, graph.gapCodes), ...saidAll(candidate?.gaps, candidate?.gapCodes)]" :key="gap">{{ gap }}</p>
  </section>
</template>

<style scoped>
.fault { min-width:0; overflow-wrap:anywhere; }
.finding,.calls > * { display:flex; flex-wrap:wrap; align-items:center; gap:8px; }
.calls button { background:var(--panel); color:var(--muted); border:1px solid var(--line); border-radius:8px; padding:6px 11px; font:inherit; }
.calls button:is(:hover,[aria-pressed=true]) { color:var(--accent); background:var(--tint); border-color:var(--accent); }
.finding { color:var(--danger); background:color-mix(in srgb,var(--danger) 6%,var(--panel)); border-radius:8px; padding:13px 16px; gap:12px; flex-wrap:nowrap; margin-bottom:14px; }
.finding small { display:block; font-size:13px; color:inherit; }
.finding strong { font-size:18px; margin-right:12px; }
.calls > * { width:100%; justify-content:space-between; margin:6px 0; text-align:left; }
.calls > div { cursor:default; border:0; border-bottom:1px solid var(--line); border-radius:0; padding:12px 0; color:inherit; }
aside { border-top:1px solid var(--line); margin-top:12px; padding-top:16px; display:grid; grid-template-columns:2fr 3fr; gap:18px; font-size:14px; }
aside p { margin:5px 0; color:var(--muted); }
.propagation { color:var(--danger); font-weight:600; }
.association { color:var(--muted); }
summary { cursor:pointer; color:var(--accent); padding-block:6px; }
@media(max-width:760px){aside { grid-template-columns:1fr; gap:8px; }}
</style>
